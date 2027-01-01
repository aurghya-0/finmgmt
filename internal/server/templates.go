package server

// layoutTemplate is shared by every HTML page. Styling is embedded so the
// hosted dashboard works without external assets or network access.
const layoutTemplate = `{{define "layout"}}<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta http-equiv="refresh" content="60">
<title>{{.Title}} · finmgmt</title>
<style>
:root {
  color-scheme: light dark;
  --bg: #f6f4ef;
  --surface: #fffdf9;
  --surface-2: #efede6;
  --ink: #1f2320;
  --muted: #6b7068;
  --line: #ddd9cf;
  --accent: #236b4e;
  --accent-soft: #dfeee5;
  --pos: #1d7a50;
  --neg: #b43b31;
  --warn: #9a640f;
  --radius: 14px;
  --shadow: 0 1px 0 rgba(31,35,32,.04), 0 10px 30px -24px rgba(31,35,32,.35);
}
@media (prefers-color-scheme: dark) {
  :root {
    --bg: #121513;
    --surface: #1a1f1b;
    --surface-2: #222923;
    --ink: #e9ece5;
    --muted: #9aa298;
    --line: #303932;
    --accent: #6bc79a;
    --accent-soft: #1d3528;
    --pos: #6bc79a;
    --neg: #ef8d81;
    --warn: #e3b264;
    --shadow: 0 1px 0 rgba(0,0,0,.2), 0 14px 40px -28px rgba(0,0,0,.8);
  }
}
* { box-sizing: border-box; }
html { -webkit-text-size-adjust: 100%; }
body {
  margin: 0;
  background: var(--bg);
  color: var(--ink);
  font: 15px/1.5 ui-sans-serif, system-ui, -apple-system, "Segoe UI", Roboto, sans-serif;
  font-variant-numeric: tabular-nums;
}
a { color: inherit; }
.wrap { max-width: 1120px; margin: 0 auto; padding: 0 22px 42px; }
header.top {
  display: flex; align-items: center; gap: 24px; flex-wrap: wrap;
  padding: 20px 0 16px; margin-bottom: 22px;
  border-bottom: 1px solid var(--line);
}
.brand {
  font: 700 20px/1 ui-serif, Georgia, "Times New Roman", serif;
  letter-spacing: -.02em; text-decoration: none; display: inline-flex; align-items: center; gap: 9px;
}
.brand .dot { width: 11px; height: 11px; border-radius: 50%; background: var(--accent); display: inline-block; }
nav { display: flex; align-items: center; gap: 6px; flex-wrap: wrap; margin-left: auto; }
nav a, nav button {
  font: inherit; font-size: 14px; color: var(--muted); text-decoration: none;
  background: none; border: 0; cursor: pointer; padding: 7px 10px; border-radius: 8px;
}
nav a:hover, nav button:hover { color: var(--ink); background: var(--surface-2); }
nav a.active { color: var(--ink); background: var(--surface-2); font-weight: 600; }
nav form { margin: 0; display: inline; }
h1 { font: 600 27px/1.2 ui-serif, Georgia, "Times New Roman", serif; letter-spacing: -.01em; margin: 0 0 4px; }
h2 { font-size: 14px; font-weight: 650; letter-spacing: .01em; margin: 0; }
.sub { color: var(--muted); margin: 0 0 20px; }
.eyebrow { text-transform: uppercase; letter-spacing: .08em; font-size: 11px; font-weight: 650; color: var(--muted); margin: 0 0 6px; }
.cards { display: grid; grid-template-columns: 1.4fr 1fr 1fr; gap: 14px; margin-bottom: 14px; }
.cards.four { grid-template-columns: repeat(4, 1fr); }
.cards.three { grid-template-columns: repeat(3, 1fr); }
.card {
  background: var(--surface); border: 1px solid var(--line); border-radius: var(--radius);
  padding: 17px 18px; box-shadow: var(--shadow); min-width: 0;
}
.card.hero { background: linear-gradient(135deg, var(--surface), var(--accent-soft)); }
.metric { font-size: 26px; font-weight: 700; letter-spacing: -.02em; line-height: 1.15; margin: 2px 0 3px; }
.metric.small { font-size: 21px; }
.note { color: var(--muted); font-size: 13px; margin: 0; }
.pos { color: var(--pos); }
.neg { color: var(--neg); }
.warn { color: var(--warn); }
.grid2 { display: grid; grid-template-columns: 1.15fr .85fr; gap: 14px; align-items: start; }
.panel { margin-bottom: 14px; }
.panel-head { display: flex; align-items: baseline; justify-content: space-between; gap: 12px; margin-bottom: 12px; }
.panel-head a { color: var(--accent); text-decoration: none; font-size: 13px; font-weight: 600; }
.panel-head a:hover { text-decoration: underline; }
.table-wrap { overflow-x: auto; margin: 0 -4px; }
table { width: 100%; border-collapse: collapse; font-size: 14px; }
th {
  text-align: left; font-size: 11px; letter-spacing: .07em; text-transform: uppercase;
  color: var(--muted); font-weight: 650; padding: 0 8px 8px; white-space: nowrap;
}
td { padding: 10px 8px; border-top: 1px solid var(--line); vertical-align: top; }
td.num, th.num { text-align: right; white-space: nowrap; }
td.strong { font-weight: 600; }
.muted { color: var(--muted); }
.tag {
  display: inline-block; font-size: 11px; color: var(--muted); background: var(--surface-2);
  padding: 1px 6px; border-radius: 99px; margin-left: 5px; vertical-align: 1px;
}
.excluded { text-decoration: line-through; opacity: .65; }
.bar-row { display: grid; grid-template-columns: minmax(90px, 1fr) 2fr auto; gap: 10px; align-items: center; padding: 6px 0; font-size: 13px; }
progress {
  appearance: none; -webkit-appearance: none; width: 100%; height: 7px; border: 0;
  border-radius: 99px; background: var(--surface-2); overflow: hidden;
}
progress::-webkit-progress-bar { background: var(--surface-2); border-radius: 99px; }
progress::-webkit-progress-value { background: var(--accent); border-radius: 99px; }
progress::-moz-progress-bar { background: var(--accent); border-radius: 99px; }
progress.over::-webkit-progress-value { background: var(--neg); }
progress.over::-moz-progress-bar { background: var(--neg); }
.stack { display: grid; gap: 10px; }
.kv { display: flex; justify-content: space-between; gap: 12px; padding: 8px 0; border-top: 1px solid var(--line); font-size: 14px; }
.kv:first-child { border-top: 0; padding-top: 0; }
.empty { color: var(--muted); font-size: 14px; padding: 10px 0 4px; margin: 0; }
.filters {
  display: flex; flex-wrap: wrap; gap: 10px; align-items: end; margin: 0 0 16px;
  background: var(--surface); border: 1px solid var(--line); border-radius: var(--radius);
  padding: 13px 14px; box-shadow: var(--shadow);
}
.field { display: grid; gap: 4px; min-width: 130px; flex: 1; }
.field label { font-size: 11px; text-transform: uppercase; letter-spacing: .07em; color: var(--muted); font-weight: 650; }
input, select, button.btn {
  font: inherit; font-size: 14px; color: var(--ink); background: var(--bg);
  border: 1px solid var(--line); border-radius: 8px; padding: 8px 10px; min-height: 38px;
}
button.btn { background: var(--accent); color: #fff; border-color: transparent; font-weight: 600; cursor: pointer; padding: 8px 16px; }
button.btn:hover { filter: brightness(1.06); }
@media (prefers-color-scheme: dark) { button.btn { color: #101611; } }
:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
.alert { background: var(--surface-2); border: 1px solid var(--line); border-left: 4px solid var(--warn); padding: 10px 12px; border-radius: 8px; margin-bottom: 14px; font-size: 14px; }
footer {
  margin-top: 28px; padding-top: 14px; border-top: 1px solid var(--line);
  display: flex; justify-content: space-between; gap: 12px; flex-wrap: wrap;
  color: var(--muted); font-size: 12px;
}
.login-wrap { min-height: 100vh; display: grid; place-items: center; padding: 24px; }
.login-card { width: min(400px, 100%); }
.login-card h1 { font-size: 24px; margin-bottom: 6px; }
.login-card .field { margin: 16px 0; }
.login-card button.btn { width: 100%; }
@media (max-width: 860px) {
  .cards, .cards.four, .cards.three { grid-template-columns: 1fr 1fr; }
  .cards .hero { grid-column: 1 / -1; }
  .grid2 { grid-template-columns: 1fr; }
}
@media (max-width: 520px) {
  .wrap { padding: 0 14px 30px; }
  .cards, .cards.four, .cards.three { grid-template-columns: 1fr; }
  .metric { font-size: 23px; }
  nav { margin-left: 0; width: 100%; }
}
</style>
</head>
<body>
{{if eq .Page "login"}}{{template "content" .}}{{else}}
<div class="wrap">
<header class="top">
  <a class="brand" href="/"><span class="dot"></span>finmgmt</a>
  <nav aria-label="Main">
    <a href="/" class="{{if eq .Page "dashboard"}}active{{end}}">Overview</a>
    <a href="/transactions" class="{{if eq .Page "transactions"}}active{{end}}">Transactions</a>
    <a href="/friends" class="{{if eq .Page "friends"}}active{{end}}">Friends</a>
    {{if .AuthEnabled}}<form method="post" action="/logout"><button type="submit">Sign out</button></form>{{end}}
  </nav>
</header>
{{template "content" .}}
<footer>
  <span>{{if .Meta.Revision}}Synced {{.MetaUpdated}} · {{.MetaRevision}}{{else}}No snapshot synced yet{{end}}</span>
  <span>Read-only mirror · generated {{.Meta.ServerTime}}</span>
</footer>
</div>
{{end}}
</body>
</html>{{end}}`

const dashboardPage = `{{define "content"}}
<main>
  <h1>{{.MonthLabel}}</h1>
  <p class="sub">A read-only view of your synced finmgmt database.</p>

  {{if eq .Meta.Revision 0}}
  <div class="alert">No snapshot has been synced yet. Run <strong>finmgmt sync</strong> from your computer to publish your data.</div>
  {{end}}

  <section class="cards" aria-label="Summary">
    <div class="card hero">
      <p class="eyebrow">Net worth</p>
      <div class="metric">{{.NetWorth}}</div>
      <p class="note">Assets {{.Assets}} · Liabilities {{.Liabilities}}</p>
    </div>
    <div class="card">
      <p class="eyebrow">Income · {{.MonthLabel}}</p>
      <div class="metric small pos">{{.Income}}</div>
      <p class="note">Money in this month</p>
    </div>
    <div class="card">
      <p class="eyebrow">Spending · {{.MonthLabel}}</p>
      <div class="metric small">{{.Expenses}}</div>
      <p class="note">Net <span class="{{.NetClass}}">{{.Net}}</span>{{if .HasIncome}} · Savings {{.SavingsRate}}%{{end}}</p>
    </div>
  </section>

  <div class="grid2">
    <div>
      <section class="card panel">
        <div class="panel-head">
          <h2>Accounts</h2>
          <span class="muted">{{len .Accounts}} account(s)</span>
        </div>
        {{if .Accounts}}
        <div class="table-wrap">
        <table>
          <thead><tr><th>Account</th><th>Type</th><th class="num">Balance</th></tr></thead>
          <tbody>
          {{range .Accounts}}
            <tr>
              <td class="strong{{if .Excluded}} excluded{{end}}">{{.Name}}</td>
              <td class="muted">{{.Kind}}{{if .Excluded}} · excluded{{end}}</td>
              <td class="num">{{.Balance}} <span class="tag">{{.Currency}}</span></td>
            </tr>
          {{end}}
          </tbody>
        </table>
        </div>
        {{else}}<p class="empty">No accounts yet.</p>{{end}}
      </section>

      <section class="card panel">
        <div class="panel-head">
          <h2>Recent transactions</h2>
          <a href="/transactions">View all</a>
        </div>
        {{if .Recent}}
        <div class="table-wrap">
        <table>
          <thead><tr><th>Date</th><th>Description</th><th>Account</th><th class="num">Amount</th></tr></thead>
          <tbody>
          {{range .Recent}}
            <tr>
              <td class="muted">{{.Date}}</td>
              <td class="strong">{{.Description}}{{range .Tags}}<span class="tag">{{.}}</span>{{end}}</td>
              <td class="muted">{{.Account}}{{if .Category}} · {{.Category}}{{end}}</td>
              <td class="num {{if .Inbound}}pos{{end}}">{{.Amount}}</td>
            </tr>
          {{end}}
          </tbody>
        </table>
        </div>
        {{else}}<p class="empty">No transactions this month yet.</p>{{end}}
      </section>

      <section class="card panel">
        <div class="panel-head">
          <h2>Spending by category</h2>
          <span class="muted">{{.MonthLabel}}</span>
        </div>
        {{if .Spending}}
          {{range .Spending}}
          <div class="bar-row">
            <span>{{.Name}}</span>
            <progress max="100" value="{{.Width}}"></progress>
            <span><strong>{{.Total}}</strong> <span class="muted">{{.Share}}</span></span>
          </div>
          {{end}}
        {{else}}<p class="empty">No spending recorded this month.</p>{{end}}
      </section>
    </div>

    <div>
      <section class="card panel">
        <div class="panel-head"><h2>Upcoming bills</h2><span class="muted">next 14 days</span></div>
        {{if .Bills}}
          {{range .Bills}}
          <div class="kv">
            <span><strong>{{.Name}}</strong><br><span class="muted">{{.Due}} · {{.Account}}{{if .Overdue}} · <span class="warn">overdue</span>{{end}}</span></span>
            <span class="{{if .Inbound}}pos{{end}}">{{.Amount}}</span>
          </div>
          {{end}}
        {{else}}<p class="empty">Nothing due in the next 14 days.</p>{{end}}
      </section>

      <section class="card panel">
        <div class="panel-head"><h2>Budgets</h2><span class="muted">{{.MonthLabel}}</span></div>
        {{if .Budgets}}
          {{range .Budgets}}
          <div style="padding:7px 0">
            <div class="bar-row" style="padding:0 0 4px; grid-template-columns: 1fr auto">
              <span><strong>{{.Category}}</strong>{{if .Rollover}} <span class="tag">rollover</span>{{end}}</span>
              <span class="muted">{{.Spent}} / {{.Available}}</span>
            </div>
            <progress max="100" value="{{.Width}}"{{if .Over}} class="over"{{end}}></progress>
            <div class="note" style="margin-top:4px">{{if .Over}}Over by <span class="neg">{{.Remaining}}</span>{{else}}Left {{.Remaining}}{{end}}</div>
          </div>
          {{end}}
        {{else}}<p class="empty">No budgets set.</p>{{end}}
      </section>

      <section class="card panel">
        <div class="panel-head"><h2>Goals</h2></div>
        {{if .Goals}}
          {{range .Goals}}
          <div style="padding:7px 0">
            <div class="bar-row" style="padding:0 0 4px; grid-template-columns: 1fr auto">
              <span><strong>{{.Name}}</strong>{{if .Due}} <span class="muted">· {{.Due}}</span>{{end}}</span>
              <span class="muted">{{.Saved}} / {{.Target}}</span>
            </div>
            <progress max="100" value="{{.Width}}"></progress>
          </div>
          {{end}}
        {{else}}<p class="empty">No savings goals yet.</p>{{end}}
      </section>

      <section class="card panel">
        <div class="panel-head"><h2>Friends</h2><a href="/friends">Details</a></div>
        {{if .HasFriends}}
          <div class="kv"><span>Owed to you</span><span class="pos">{{.Receivable}}</span></div>
          <div class="kv"><span>You owe</span><span class="neg">{{.Payable}}</span></div>
          <div class="kv"><span><strong>Net</strong></span><span><strong>{{.FriendsNet}}</strong></span></div>
        {{else}}<p class="empty">No shared expenses or loans yet.</p>{{end}}
      </section>
    </div>
  </div>
</main>
{{end}}`

const transactionsPage = `{{define "content"}}
<main>
  <h1>Transactions</h1>
  <p class="sub">Search your synced transactions. Newest first, up to 200 rows.</p>

  <form class="filters" method="get" action="/transactions">
    <div class="field" style="flex:2; min-width:200px">
      <label for="q">Search</label>
      <input id="q" name="q" value="{{.Query}}" placeholder="description, account, tag:name">
    </div>
    <div class="field">
      <label for="month">Month</label>
      <input id="month" name="month" value="{{.Month}}" placeholder="2027-03" inputmode="numeric">
    </div>
    <div class="field">
      <label for="account">Account</label>
      <select id="account" name="account">
        <option value="">All accounts</option>
        {{range .Accounts}}<option value="{{.ID}}"{{if .Selected}} selected{{end}}>{{.Name}}</option>{{end}}
      </select>
    </div>
    <div class="field">
      <label for="direction">Type</label>
      <select id="direction" name="direction">
        <option value="">All</option>
        <option value="out"{{if eq .Direction "out"}} selected{{end}}>Expenses</option>
        <option value="in"{{if eq .Direction "in"}} selected{{end}}>Income</option>
      </select>
    </div>
    <button class="btn" type="submit">Apply</button>
  </form>

  {{if .FilterError}}<div class="alert">{{.FilterError}}</div>{{end}}

  <section class="card panel">
    <div class="panel-head">
      <h2>{{len .Transactions}} transaction(s)</h2>
      {{if .ShowingNote}}<span class="muted">{{.ShowingNote}}</span>{{end}}
    </div>
    {{if .Transactions}}
    <div class="table-wrap">
    <table>
      <thead><tr><th>Date</th><th>Description</th><th>Account</th><th>Category</th><th class="num">Amount</th></tr></thead>
      <tbody>
      {{range .Transactions}}
        <tr>
          <td class="muted">{{.Date}}</td>
          <td class="strong">{{.Description}}{{range .Tags}}<span class="tag">{{.}}</span>{{end}}</td>
          <td class="muted">{{.Account}}</td>
          <td class="muted">{{if .Category}}{{.Category}}{{else}}—{{end}}</td>
          <td class="num {{if .Inbound}}pos{{end}}">{{.Amount}}</td>
        </tr>
      {{end}}
      </tbody>
    </table>
    </div>
    {{else}}<p class="empty">No transactions match those filters.</p>{{end}}
  </section>
</main>
{{end}}`

const friendsPage = `{{define "content"}}
<main>
  <h1>Friends &amp; splits</h1>
  <p class="sub">Shared expenses, loans and repayments tracked in your synced database.</p>

  <section class="cards three" aria-label="Balances">
    <div class="card">
      <p class="eyebrow">Owed to you</p>
      <div class="metric small pos">{{.Receivable}}</div>
    </div>
    <div class="card">
      <p class="eyebrow">You owe</p>
      <div class="metric small neg">{{.Payable}}</div>
    </div>
    <div class="card">
      <p class="eyebrow">Net</p>
      <div class="metric small {{.NetClass}}">{{.Net}}</div>
    </div>
  </section>

  <section class="card panel">
    <div class="panel-head">
      <h2>People</h2>
      <span class="muted">{{len .People}} friend(s)</span>
    </div>
    {{if .People}}
    <div class="table-wrap">
    <table>
      <thead><tr><th>Name</th><th>Status</th><th class="num">Balance</th></tr></thead>
      <tbody>
      {{range .People}}
        <tr>
          <td class="strong">{{.Name}}</td>
          <td class="muted">{{.Status}}</td>
          <td class="num {{if .Owed}}pos{{end}}{{if .Settled}} muted{{end}}">{{.Balance}}</td>
        </tr>
      {{end}}
      </tbody>
    </table>
    </div>
    {{else}}<p class="empty">No saved friends yet.</p>{{end}}
  </section>
</main>
{{end}}`

const loginPage = `{{define "content"}}
<div class="login-wrap">
  <div class="card login-card">
    <div class="brand" style="margin-bottom:16px"><span class="dot"></span>finmgmt</div>
    <h1>Sign in</h1>
    <p class="note">Enter the server token configured on your VPS.</p>
    {{if .Error}}<div class="alert" style="margin-top:16px">{{.Error}}</div>{{end}}
    <form method="post" action="/login">
      <input type="hidden" name="next" value="{{.Next}}">
      <div class="field">
        <label for="token">Server token</label>
        <input id="token" name="token" type="password" autocomplete="current-password" autofocus required>
      </div>
      <button class="btn" type="submit">Sign in</button>
    </form>
  </div>
</div>
{{end}}`
