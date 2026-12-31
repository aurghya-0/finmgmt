package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/aurghya-0/finmgmt/internal/money"
)

// fxMicros is the scale of stored exchange rates: rate_micros / 1_000_000.
const fxMicros = 1_000_000

// FXRate is one stored exchange rate: 1 unit of Base equals RateMicros/1e6
// units of Quote on Date.
type FXRate struct {
	Base       string
	Quote      string
	Date       string
	RateMicros int64
}

// ParseFXRate parses a decimal rate string such as "0.92" or "150.25" into
// micros (millionths), rounding half away from zero beyond six decimals.
func ParseFXRate(s string) (int64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, fmt.Errorf("rate is required")
	}
	if strings.HasPrefix(s, "-") {
		return 0, fmt.Errorf("rate must be greater than zero")
	}
	parts := strings.SplitN(s, ".", 2)
	wholeStr := parts[0]
	if wholeStr == "" {
		wholeStr = "0"
	}
	for _, r := range wholeStr {
		if r < '0' || r > '9' {
			return 0, fmt.Errorf("invalid rate %q", s)
		}
	}
	whole, err := strconv.ParseInt(wholeStr, 10, 64)
	if err != nil || whole > (1<<62)/fxMicros {
		return 0, fmt.Errorf("invalid rate %q", s)
	}
	frac := ""
	if len(parts) == 2 {
		frac = parts[1]
		for _, r := range frac {
			if r < '0' || r > '9' {
				return 0, fmt.Errorf("invalid rate %q", s)
			}
		}
	}
	roundUp := false
	if len(frac) > 6 {
		roundUp = frac[6] >= '5'
		frac = frac[:6]
	}
	for len(frac) < 6 {
		frac += "0"
	}
	fracMicros := int64(0)
	if frac != "" {
		fracMicros, _ = strconv.ParseInt(frac, 10, 64)
	}
	micros := whole*fxMicros + fracMicros
	if roundUp {
		micros++
	}
	if micros <= 0 {
		return 0, fmt.Errorf("rate must be greater than zero")
	}
	return micros, nil
}

// FormatFXRate renders micros as a trimmed decimal string.
func FormatFXRate(micros int64) string {
	whole := micros / fxMicros
	frac := micros % fxMicros
	if frac == 0 {
		return strconv.FormatInt(whole, 10)
	}
	return strings.TrimRight(fmt.Sprintf("%d.%06d", whole, frac), "0")
}

func normalizeCurrencyPair(base, quote string) (string, string, error) {
	base = strings.ToUpper(strings.TrimSpace(base))
	quote = strings.ToUpper(strings.TrimSpace(quote))
	if base == "" || quote == "" {
		return "", "", errInvalid("base and quote currencies are required")
	}
	if !money.Known(base) {
		return "", "", fmt.Errorf("unknown currency %q", base)
	}
	if !money.Known(quote) {
		return "", "", fmt.Errorf("unknown currency %q", quote)
	}
	if base == quote {
		return "", "", errInvalid("base and quote currencies must differ")
	}
	return base, quote, nil
}

// SetFXRate stores the rate for base→quote on date (1 base = rate quote).
func (s *Store) SetFXRate(base, quote string, rateMicros int64, date string) error {
	base, quote, err := normalizeCurrencyPair(base, quote)
	if err != nil {
		return err
	}
	if rateMicros <= 0 {
		return errInvalid("rate must be greater than zero")
	}
	if _, err := time.Parse("2006-01-02", date); err != nil {
		return fmt.Errorf("invalid rate date %q (use YYYY-MM-DD)", date)
	}
	_, err = s.DB.Exec(`INSERT INTO fx_rates(base, quote, date, rate_micros) VALUES (?, ?, ?, ?)
		ON CONFLICT(base, quote, date) DO UPDATE SET rate_micros = excluded.rate_micros`,
		base, quote, date, rateMicros)
	return err
}

// FXRates lists stored rates ordered by pair and newest date first.
func (s *Store) FXRates() ([]FXRate, error) {
	rows, err := s.DB.Query(`SELECT base, quote, date, rate_micros FROM fx_rates ORDER BY base, quote, date DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []FXRate
	for rows.Next() {
		var r FXRate
		if err := rows.Scan(&r.Base, &r.Quote, &r.Date, &r.RateMicros); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// DeleteFXRate removes one stored rate.
func (s *Store) DeleteFXRate(base, quote, date string) error {
	res, err := s.DB.Exec(`DELETE FROM fx_rates WHERE base = ? AND quote = ? AND date = ?`,
		strings.ToUpper(strings.TrimSpace(base)), strings.ToUpper(strings.TrimSpace(quote)), date)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// FXRateAt finds the latest rate on or before date for from→to. If no direct
// rate exists it falls back to the inverse pair and reports inverse=true.
// ok is false when no usable rate is stored.
func (s *Store) FXRateAt(from, to, date string) (rateMicros int64, inverse, ok bool, err error) {
	from = strings.ToUpper(strings.TrimSpace(from))
	to = strings.ToUpper(strings.TrimSpace(to))
	if from == "" {
		from = to
	}
	if to == "" {
		to = from
	}
	if from == to {
		return fxMicros, false, true, nil
	}
	err = s.DB.QueryRow(`SELECT rate_micros FROM fx_rates
		WHERE base = ? AND quote = ? AND date <= ? ORDER BY date DESC LIMIT 1`, from, to, date).Scan(&rateMicros)
	if err == nil {
		return rateMicros, false, true, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, false, false, err
	}
	err = s.DB.QueryRow(`SELECT rate_micros FROM fx_rates
		WHERE base = ? AND quote = ? AND date <= ? ORDER BY date DESC LIMIT 1`, to, from, date).Scan(&rateMicros)
	if err == nil {
		return rateMicros, true, true, nil
	}
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, false, nil
	}
	return 0, false, false, err
}

// roundDiv divides n by d rounding halves away from zero.
func roundDiv(n, d int64) int64 {
	if d == 0 {
		return 0
	}
	neg := (n < 0) != (d < 0)
	if n < 0 {
		n = -n
	}
	if d < 0 {
		d = -d
	}
	q := (n + d/2) / d
	if neg {
		return -q
	}
	return q
}

// ConvertCents converts amount from currency from to currency to using the
// latest rate on or before date. Rounding is half away from zero. When no rate
// is available it returns the original amount with ok=false (1:1 fallback).
func (s *Store) ConvertCents(amount int64, from, to, date string) (int64, bool, error) {
	from = strings.ToUpper(strings.TrimSpace(from))
	to = strings.ToUpper(strings.TrimSpace(to))
	if from == "" {
		from = to
	}
	if to == "" {
		to = from
	}
	if from == to {
		return amount, true, nil
	}
	rate, inverse, ok, err := s.FXRateAt(from, to, date)
	if err != nil {
		return amount, false, err
	}
	if !ok {
		return amount, false, nil
	}
	if inverse {
		return roundDiv(amount*fxMicros, rate), true, nil
	}
	return roundDiv(amount*rate, fxMicros), true, nil
}

// DisplayCurrency returns the currency used for aggregated values: the
// display_currency setting when present, otherwise the legacy currency
// setting (USD by default).
func (s *Store) DisplayCurrency() string {
	if v := strings.ToUpper(strings.TrimSpace(s.GetSetting("display_currency", ""))); v != "" {
		return v
	}
	return s.Currency()
}

// convertToDisplay converts amount from currency (empty = display) to the
// display currency at date, falling back to 1:1 when no rate is stored.
func (s *Store) convertToDisplay(amount int64, currency, date string) (int64, error) {
	display := s.DisplayCurrency()
	if currency == "" {
		currency = display
	}
	converted, _, err := s.ConvertCents(amount, currency, display, date)
	return converted, err
}

// hasForeignAccounts reports whether any account uses a currency other than
// the display currency.
func (s *Store) hasForeignAccounts() (bool, error) {
	var n int
	err := s.DB.QueryRow(`SELECT COUNT(*) FROM accounts
		WHERE currency <> '' AND UPPER(currency) <> ?`, s.DisplayCurrency()).Scan(&n)
	return n > 0, err
}

// MissingFXRates lists account currencies that have no rate to the display
// currency as of today (they fall back to 1:1 in aggregates).
func (s *Store) MissingFXRates() ([]string, error) {
	display := s.DisplayCurrency()
	rows, err := s.DB.Query(`SELECT DISTINCT UPPER(currency) FROM accounts
		WHERE currency <> '' AND UPPER(currency) <> ? ORDER BY 1`, display)
	if err != nil {
		return nil, err
	}
	var currencies []string
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			rows.Close()
			return nil, err
		}
		currencies = append(currencies, c)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	today := time.Now().Format("2006-01-02")
	var missing []string
	for _, c := range currencies {
		_, _, ok, err := s.FXRateAt(c, display, today)
		if err != nil {
			return nil, err
		}
		if !ok {
			missing = append(missing, c+"→"+display)
		}
	}
	return missing, nil
}
