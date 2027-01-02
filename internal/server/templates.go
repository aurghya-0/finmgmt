package server

// layoutTemplate is shared by every HTML page. Styling is embedded so the
// hosted dashboard works without external assets or network access.
const layoutTemplate = `{{define "layout"}}<!doctype html>
<html lang="en" data-theme="{{.Theme}}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta http-equiv="refresh" content="60">
<title>{{.Title}} · finmgmt</title>
<style>
:root {
  color-scheme: light;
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
  --btn-ink: #ffffff;
  --radius: 14px;
  --chart-1: #236b4e;
  --chart-2: #c9873a;
  --chart-3: #4a7fb5;
  --chart-4: #b45a7c;
  --chart-5: #7b6bb0;
  --chart-6: #8a9a5b;
}
@media (prefers-color-scheme: dark) {
  :root[data-theme="auto"] {
    color-scheme: dark;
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
    --btn-ink: #101611;
    --chart-1: #6bc79a;
    --chart-2: #e3b264;
    --chart-3: #7fb3ea;
    --chart-4: #ef8d81;
    --chart-5: #b59ce6;
    --chart-6: #a6c26b;
  }
}
:root[data-theme="dark"] {
  color-scheme: dark;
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
  --btn-ink: #101611;
  --chart-1: #6bc79a;
  --chart-2: #e3b264;
  --chart-3: #7fb3ea;
  --chart-4: #ef8d81;
  --chart-5: #b59ce6;
  --chart-6: #a6c26b;
}
* { box-sizing: border-box; }
html { -webkit-text-size-adjust: 100%; scrollbar-color: var(--line) transparent; }
:root { accent-color: var(--accent); }
body {
  margin: 0;
  background: var(--bg);
  color: var(--ink);
  caret-color: var(--accent);
  font: 15px/1.5 ui-sans-serif, system-ui, -apple-system, "Segoe UI", Roboto, sans-serif;
  font-variant-numeric: tabular-nums;
}
::selection { background: var(--accent-soft); color: var(--ink); }
a { color: inherit; text-underline-offset: 3px; }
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
.theme-switch {
  display: inline-flex; align-items: center; gap: 1px; padding: 2px; margin-left: 4px;
  border: 1px solid var(--line); border-radius: 99px;
}
.theme-switch button {
  font: inherit; font-size: 11px; line-height: 1; padding: 5px 8px; min-height: 0;
  border: 0; border-radius: 99px; background: transparent; color: var(--muted); cursor: pointer;
}
.theme-switch button:hover { color: var(--ink); background: transparent; }
.theme-switch button.active { background: var(--surface-2); color: var(--ink); font-weight: 650; }
h1 { font: 600 27px/1.2 ui-serif, Georgia, "Times New Roman", serif; letter-spacing: -.01em; margin: 0 0 4px; }
h2 { font-size: 14px; font-weight: 650; letter-spacing: .01em; margin: 0; }
.sub { color: var(--muted); margin: 0 0 20px; }
.eyebrow { text-transform: uppercase; letter-spacing: .08em; font-size: 11px; font-weight: 650; color: var(--muted); margin: 0 0 6px; }
.cards { display: grid; grid-template-columns: 1.4fr 1fr 1fr; gap: 14px; margin-bottom: 14px; }
.cards.kpi { grid-template-columns: 1.5fr 1fr 1fr 1fr; }
.cards.four { grid-template-columns: repeat(4, 1fr); }
.cards.three { grid-template-columns: repeat(3, 1fr); }
.card {
  background: var(--surface); border: 1px solid var(--line); border-radius: var(--radius);
  padding: 17px 18px; min-width: 0;
}
.card.hero { background: linear-gradient(135deg, var(--surface), var(--accent-soft)); }
.metric { font-size: 26px; font-weight: 700; letter-spacing: -.02em; line-height: 1.15; margin: 2px 0 3px; }
.metric.small { font-size: 21px; }
.note { color: var(--muted); font-size: 13px; margin: 0; }
.pos { color: var(--pos); }
.neg { color: var(--neg); }
.warn { color: var(--warn); }
.grid2 { display: grid; grid-template-columns: 1.15fr .85fr; gap: 14px; align-items: start; }
.grid2 > *, .charts-grid > * { min-width: 0; }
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
.delta { margin: 5px 0 0; font-size: 13px; font-weight: 650; }
.composition { display: flex; height: 6px; margin-top: 11px; border-radius: 99px; overflow: hidden; background: var(--surface-2); }
.composition .assets { background: var(--accent); }
.composition .liabilities { background: var(--neg); opacity: .82; }
.charts-grid { display: grid; grid-template-columns: 1.1fr .9fr; gap: 14px; margin-bottom: 14px; align-items: stretch; }
.charts-grid .card { display: flex; flex-direction: column; margin-bottom: 0; }
.charts-grid .panel-head { align-items: center; }
.chart-wrap { overflow-x: auto; margin: 0 -4px; padding: 0 4px; scrollbar-width: thin; }
.tx-table td:first-child, .tx-table td:last-child { white-space: nowrap; }
.chart { display: block; width: 100%; height: auto; overflow: visible; }
.chart-grid { stroke: var(--line); stroke-width: 1; }
.chart-axis { fill: var(--muted); font-size: 10.5px; font-family: inherit; }
.chart-line { fill: none; stroke: var(--accent); stroke-width: 2.5; stroke-linecap: round; stroke-linejoin: round; }
.chart-area { fill: url(#nwFill); }
.chart-dot { fill: var(--surface); stroke: var(--accent); stroke-width: 2; }
.chart-dot-last { fill: var(--accent); stroke: var(--surface); stroke-width: 2; }
.chart-bar-in { fill: var(--accent); }
.chart-bar-out { fill: var(--neg); opacity: .82; }
.chart-legend { display: flex; align-items: center; gap: 12px; flex-wrap: wrap; font-size: 12px; color: var(--muted); }
.chart-legend .swatch { display: inline-block; width: 8px; height: 8px; border-radius: 2px; margin-right: 5px; }
.chart-legend .swatch.in { background: var(--accent); }
.chart-legend .swatch.out { background: var(--neg); }
.chart-note { margin: 10px 0 0; font-size: 12.5px; color: var(--muted); }
.chart-note .pos, .chart-note .neg { font-weight: 650; }
.spark { display: block; width: 100%; max-width: 150px; height: 32px; margin-top: 10px; overflow: visible; }
.spark-line { fill: none; stroke-width: 2; stroke-linecap: round; stroke-linejoin: round; }
.spark-in { stroke: var(--pos); }
.spark-out { stroke: var(--neg); }
.spark-dot { stroke: var(--surface); stroke-width: 1.5; }
.spark-dot-in { fill: var(--pos); }
.spark-dot-out { fill: var(--neg); }
.gauge { height: 7px; border-radius: 99px; background: var(--surface-2); overflow: hidden; margin: 10px 0 9px; }
.gauge span { display: block; height: 100%; border-radius: 99px; background: var(--accent); }
.gauge .pos { background: var(--pos); }
.gauge .warn { background: var(--warn); }
.gauge .neg { background: var(--neg); }
progress.warn::-webkit-progress-value { background: var(--warn); }
progress.warn::-moz-progress-bar { background: var(--warn); }
.grid2.equal { align-items: stretch; }
.grid2.equal > .card.panel { display: flex; flex-direction: column; margin-bottom: 0; }
.heat-grid { display: grid; grid-template-columns: repeat(7, minmax(0, 1fr)); gap: 5px; margin-top: 2px; }
.heat-dow { text-align: center; font-size: 11px; font-weight: 650; color: var(--muted); padding-bottom: 2px; }
.heat-cell, .heat-empty, .heat-quiet, .heat-1, .heat-2, .heat-3, .heat-4 {
  aspect-ratio: 2 / 1; border-radius: 7px; display: flex; align-items: center; justify-content: center;
  font-size: 12px; font-weight: 600; color: var(--muted); background: var(--surface-2);
  min-height: 30px;
}
.heat-empty { background: transparent; }
.heat-quiet { background: var(--surface-2); color: var(--muted); opacity: .78; }
.heat-1 { background: color-mix(in srgb, var(--neg) 16%, var(--surface-2)); color: var(--ink); }
.heat-2 { background: color-mix(in srgb, var(--neg) 34%, var(--surface-2)); color: var(--ink); }
.heat-3 { background: color-mix(in srgb, var(--neg) 56%, var(--surface-2)); color: var(--ink); }
.heat-4 { background: color-mix(in srgb, var(--neg) 86%, var(--surface-2)); color: var(--surface); }
.heat-cell.today { box-shadow: inset 0 0 0 2px var(--accent); }
.heat-legend { display: flex; align-items: center; gap: 5px; margin-top: 12px; font-size: 11px; color: var(--muted); }
.heat-legend .sw { width: 14px; height: 11px; min-height: 0; aspect-ratio: auto; border-radius: 3px; display: inline-block; }
.stat-row { display: grid; grid-template-columns: repeat(3, 1fr); gap: 12px; margin-top: auto; padding-top: 14px; border-top: 1px solid var(--line); }
.heat-card .stat-row { margin-top: 16px; }
.stat-row .stat-label { display: block; font-size: 10.5px; text-transform: uppercase; letter-spacing: .06em; color: var(--muted); font-weight: 650; margin-bottom: 2px; }
.stat-row strong { font-size: 14px; }
.donut-wrap { display: flex; align-items: center; gap: 22px; flex-wrap: wrap; flex: 1; }
.donut { position: relative; width: 152px; height: 152px; flex: 0 0 auto; }
.donut svg { display: block; width: 100%; height: 100%; }
.donut-track { fill: none; stroke: var(--surface-2); stroke-width: 16; }
.donut-seg { fill: none; stroke-width: 16; transition: stroke-width 120ms ease; }
.donut-seg:hover { stroke-width: 19; }
.seg-1 { stroke: var(--chart-1); }
.seg-2 { stroke: var(--chart-2); }
.seg-3 { stroke: var(--chart-3); }
.seg-4 { stroke: var(--chart-4); }
.seg-5 { stroke: var(--chart-5); }
.seg-6 { stroke: var(--chart-6); }
.donut-center { position: absolute; inset: 0; display: grid; place-content: center; text-align: center; pointer-events: none; }
.donut-center span { display: block; font-size: 10px; text-transform: uppercase; letter-spacing: .07em; color: var(--muted); font-weight: 650; }
.donut-center strong { display: block; font-size: 14px; letter-spacing: -.01em; margin-top: 1px; white-space: nowrap; }
.donut-legend { flex: 1; min-width: 190px; display: grid; gap: 8px; align-content: center; }
.legend-row { display: grid; grid-template-columns: 10px 1fr auto auto; gap: 9px; align-items: center; font-size: 13px; }
.legend-row .dot { width: 9px; height: 9px; border-radius: 3px; display: inline-block; }
.legend-row .legend-name { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.legend-row .muted { min-width: 32px; text-align: right; }
.dot.seg-1 { background: var(--chart-1); }
.dot.seg-2 { background: var(--chart-2); }
.dot.seg-3 { background: var(--chart-3); }
.dot.seg-4 { background: var(--chart-4); }
.dot.seg-5 { background: var(--chart-5); }
.dot.seg-6 { background: var(--chart-6); }
tbody tr td { transition: background-color 160ms ease; }
tbody tr:hover td { background: var(--surface-2); }
.filters {
  display: flex; flex-wrap: wrap; gap: 10px; align-items: end; margin: 0 0 16px;
  background: var(--surface); border: 1px solid var(--line); border-radius: var(--radius);
  padding: 13px 14px;
}
.field { display: grid; gap: 4px; min-width: 130px; flex: 1; }
.field label { font-size: 11px; text-transform: uppercase; letter-spacing: .07em; color: var(--muted); font-weight: 650; }
.page-head { display: flex; align-items: flex-start; justify-content: space-between; gap: 12px 20px; flex-wrap: wrap; margin-bottom: 20px; }
.page-head .sub { margin-bottom: 0; }
.month-picker { display: flex; align-items: center; gap: 6px; flex-wrap: wrap; }
.month-picker a {
  font-size: 13px; font-weight: 600; color: var(--accent); text-decoration: none;
  padding: 8px 10px; border: 1px solid var(--line); border-radius: 8px; background: var(--surface);
}
.month-picker a:hover { color: var(--ink); background: var(--surface-2); }
.month-picker input[type="month"] { width: 158px; }
.month-picker input[type="number"] { width: 98px; }
.report-controls { display: flex; align-items: center; justify-content: space-between; gap: 12px; flex-wrap: wrap; margin-bottom: 16px; }
.table-link { color: var(--accent); text-decoration: none; font-size: 13px; font-weight: 650; }
.table-link:hover { text-decoration: underline; }
.report-table { min-width: 530px; }
input, select, button.btn, a.btn {
  font: inherit; font-size: 14px; color: var(--ink); background: var(--bg);
  border: 1px solid var(--line); border-radius: 8px; padding: 8px 10px; min-height: 38px;
}
button.btn, a.btn {
  background: var(--accent); color: var(--btn-ink); border-color: transparent;
  font-weight: 600; cursor: pointer; padding: 8px 16px;
  display: inline-flex; align-items: center; justify-content: center; text-decoration: none;
}
button.btn:hover, a.btn:hover { filter: brightness(1.06); text-decoration: none; }
:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
.alert {
  background: var(--surface-2);
  background: color-mix(in srgb, var(--warn) 10%, var(--surface));
  border: 1px solid var(--line);
  border-color: color-mix(in srgb, var(--warn) 38%, var(--line));
  padding: 10px 12px; border-radius: 8px; margin-bottom: 14px; font-size: 14px;
}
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
  .cards, .cards.kpi, .cards.four, .cards.three { grid-template-columns: 1fr 1fr; }
  .cards .hero { grid-column: 1 / -1; }
  .grid2, .charts-grid { grid-template-columns: 1fr; }
}
@media (max-width: 520px) {
  .wrap { padding: 0 14px 30px; }
  .cards, .cards.kpi, .cards.four, .cards.three { grid-template-columns: 1fr; }
  .metric { font-size: 23px; }
  nav { margin-left: 0; width: 100%; }
  .chart-axis { font-size: 15px; }
  .stat-row { grid-template-columns: 1fr; gap: 8px; }
  .heat-cell, .heat-empty, .heat-quiet, .heat-1, .heat-2, .heat-3, .heat-4 { font-size: 11px; border-radius: 5px; min-height: 24px; }
}
@media (max-width: 620px) {
  .tx-recent { min-width: 0; width: 100%; }
  .tx-recent .col-meta { display: none; }
  .tx-recent th, .tx-recent td { padding-left: 4px; padding-right: 4px; }
  .tx-table:not(.tx-recent) { min-width: 500px; }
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
    <a href="/reports" class="{{if eq .Page "reports"}}active{{end}}">Reports</a>
    <a href="/friends" class="{{if eq .Page "friends"}}active{{end}}">Friends</a>
    <form class="theme-switch" method="post" action="/theme" aria-label="Theme">
      <input type="hidden" name="next" value="{{.NextPath}}">
      <button type="submit" name="theme" value="auto" class="{{if eq .Theme "auto"}}active{{end}}" aria-pressed="{{if eq .Theme "auto"}}true{{else}}false{{end}}">Auto</button>
      <button type="submit" name="theme" value="light" class="{{if eq .Theme "light"}}active{{end}}" aria-pressed="{{if eq .Theme "light"}}true{{else}}false{{end}}">Light</button>
      <button type="submit" name="theme" value="dark" class="{{if eq .Theme "dark"}}active{{end}}" aria-pressed="{{if eq .Theme "dark"}}true{{else}}false{{end}}">Dark</button>
    </form>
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
  <div class="page-head">
    <div>
      <h1>{{.MonthLabel}}</h1>
      <p class="sub">A read-only view of your synced finmgmt database.</p>
    </div>
    <form class="month-picker" method="get" action="/" aria-label="Choose month">
      <a href="/?month={{.PrevMonth}}" aria-label="Previous month">Prev</a>
      <input type="month" name="month" value="{{.Month}}" placeholder="YYYY-MM" aria-label="Month">
      <button class="btn" type="submit">Show</button>
      <a href="/?month={{.NextMonth}}" aria-label="Next month">Next</a>
    </form>
  </div>

  {{if .MonthError}}<div class="alert">{{.MonthError}}</div>{{end}}
  {{if eq .Meta.Revision 0}}
  <div class="alert">No snapshot has been synced yet. Run <strong>finmgmt sync</strong> from your computer to publish your data.</div>
  {{end}}

  <section class="cards kpi" aria-label="Summary">
    <div class="card hero">
      <p class="eyebrow">Net worth</p>
      <div class="metric">{{.NetWorth}}</div>
      <p class="note">Assets {{.Assets}} · Liabilities {{.Liabilities}}</p>
      {{if .NetWorthChange}}<p class="delta {{.NetWorthClass}}">{{.NetWorthChange}}</p>{{end}}
      {{if .HasComposition}}
      <div class="composition" role="img" aria-label="Assets {{.Assets}} and liabilities {{.Liabilities}}">
        <span class="assets" style="width: {{.AssetPct}}%"></span>
        <span class="liabilities" style="width: {{.LiabilityPct}}%"></span>
      </div>
      {{end}}
    </div>
    <div class="card">
      <p class="eyebrow">Income · {{.MonthLabel}}</p>
      <div class="metric small pos">{{.Income}}</div>
      {{if .IncomeDelta}}<p class="delta {{.IncomeDeltaClass}}">{{.IncomeDelta}}</p>{{end}}
      {{if .IncomeSpark}}{{.IncomeSpark}}{{end}}
    </div>
    <div class="card">
      <p class="eyebrow">Spending · {{.MonthLabel}}</p>
      <div class="metric small">{{.Expenses}}</div>
      {{if .ExpenseDelta}}<p class="delta {{.ExpenseDeltaClass}}">{{.ExpenseDelta}}</p>{{end}}
      {{if .ExpenseSpark}}{{.ExpenseSpark}}{{end}}
    </div>
    <div class="card">
      <p class="eyebrow">Savings rate</p>
      <div class="metric small {{if .HasSavingsRate}}{{.SavingsClass}}{{else}}muted{{end}}">{{if .HasSavingsRate}}{{.SavingsRate}}%{{else}}—{{end}}</div>
      {{if .HasSavingsRate}}
      <div class="gauge" role="img" aria-label="Savings rate {{.SavingsRate}} percent"><span class="{{.SavingsClass}}" style="width: {{.SavingsRateWidth}}%"></span></div>
      <p class="note">Net <span class="{{.NetClass}}">{{.Net}}</span> kept this month</p>
      {{else}}<p class="note">No income recorded this month</p>{{end}}
    </div>
  </section>

  <section class="charts-grid" aria-label="Trends">
    <div class="card panel">
      <div class="panel-head">
        <h2>Net worth</h2>
        <span class="muted">{{.NetWorthRange}}</span>
      </div>
      <div class="chart-wrap">{{.NetWorthChart}}</div>
    </div>
    <div class="card panel">
      <div class="panel-head">
        <h2>Cash flow</h2>
        <div class="chart-legend" aria-label="Legend">
          <span><span class="swatch in"></span>Income</span>
          <span><span class="swatch out"></span>Spending</span>
        </div>
      </div>
      <div class="chart-wrap">{{.CashFlowChart}}</div>
      {{if .HasCashFlow}}<p class="chart-note">6-month net <span class="{{.CashFlowClass}}">{{.CashFlowNet}}</span> · In {{.CashFlowIncome}} · Out {{.CashFlowExpenses}}</p>{{end}}
    </div>
  </section>

  <div class="grid2 equal" aria-label="Spending insights">
    <section class="card panel heat-card">
      <div class="panel-head">
        <h2>Daily spending</h2>
        <span class="muted">{{.MonthLabel}}</span>
      </div>
      {{if .HasDaily}}
      <div class="heat-grid" role="group" aria-label="Daily spending for {{.MonthLabel}}">
        <span class="heat-dow">Mo</span><span class="heat-dow">Tu</span><span class="heat-dow">We</span><span class="heat-dow">Th</span><span class="heat-dow">Fr</span><span class="heat-dow">Sa</span><span class="heat-dow">Su</span>
        {{range .DailyCells}}<span class="{{.Class}}" title="{{.Title}}">{{.Day}}</span>{{end}}
      </div>
      <div class="heat-legend" aria-hidden="true">
        <span>Less</span>
        <span class="sw heat-quiet"></span>
        <span class="sw heat-1"></span>
        <span class="sw heat-2"></span>
        <span class="sw heat-3"></span>
        <span class="sw heat-4"></span>
        <span>More</span>
      </div>
      <div class="stat-row">
        <div><span class="stat-label">Avg / active day</span><strong>{{.DailyAvg}}</strong></div>
        <div><span class="stat-label">Peak day</span><strong>{{if .DailyPeakDate}}{{.DailyPeakDate}} · {{.DailyPeak}}{{else}}No spending{{end}}</strong></div>
        <div><span class="stat-label">No-spend days</span><strong>{{.DailyQuiet}}</strong></div>
      </div>
      {{else}}<p class="empty">No transactions in {{.MonthLabel}} yet.</p>{{end}}
    </section>

    <section class="card panel">
      <div class="panel-head">
        <h2>Spending by category</h2>
        <span class="muted">{{.MonthLabel}}</span>
      </div>
      {{if .Spending}}
      <div class="donut-wrap">
        <div class="donut">
          {{.SpendingDonut}}
          <div class="donut-center"><span>Total</span><strong>{{.SpendingTotal}}</strong></div>
        </div>
        <div class="donut-legend">
          {{range .Spending}}
          <div class="legend-row">
            <span class="dot seg-{{.Swatch}}"></span>
            <span class="legend-name">{{.Name}}</span>
            <strong>{{.Total}}</strong>
            <span class="muted">{{.Share}}</span>
          </div>
          {{end}}
        </div>
      </div>
      <div class="stat-row">
        <div><span class="stat-label">Top category</span><strong>{{.SpendingTopName}} · {{.SpendingTopShare}}</strong></div>
        <div><span class="stat-label">Largest spend</span><strong>{{.SpendingTopTotal}}</strong></div>
        <div><span class="stat-label">Categories</span><strong>{{.SpendingCount}}</strong></div>
      </div>
      {{else}}<p class="empty">No spending recorded this month.</p>{{end}}
    </section>
  </div>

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
        <table class="tx-table tx-recent">
          <thead><tr><th>Date</th><th>Description</th><th class="col-meta">Account</th><th class="num">Amount</th></tr></thead>
          <tbody>
          {{range .Recent}}
            <tr>
              <td class="muted">{{.Date}}</td>
              <td class="strong">{{.Description}}{{range .Tags}}<span class="tag">{{.}}</span>{{end}}</td>
              <td class="muted col-meta">{{.Account}}{{if .Category}} · {{.Category}}{{end}}</td>
              <td class="num {{if .Inbound}}pos{{end}}">{{.Amount}}</td>
            </tr>
          {{end}}
          </tbody>
        </table>
        </div>
        {{else}}<p class="empty">No transactions yet.</p>{{end}}
      </section>
    </div>

    <div>
      <section class="card panel">
        <div class="panel-head"><h2>Upcoming bills</h2><span class="muted">next 14 days</span></div>
        {{if .Bills}}
          {{range .Bills}}
          <div class="kv">
            <span><strong>{{.Name}}</strong><br><span class="muted">{{.Due}} · {{.Account}}{{if .When}} · <span class="{{if .Overdue}}warn{{else}}muted{{end}}">{{.When}}</span>{{end}}</span></span>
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
              <span class="muted">{{.Spent}} / {{.Available}} · {{.Pct}}%</span>
            </div>
            <progress max="100" value="{{.Width}}" aria-label="{{.Category}} budget"{{if .Over}} class="over"{{else if .Near}} class="warn"{{end}}></progress>
            <div class="note" style="margin-top:4px">{{if .Over}}Over by <span class="neg">{{.Remaining}}</span>{{else}}Left {{.Remaining}}{{if .Near}} · <span class="warn">close to limit</span>{{end}}{{end}}</div>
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
              <span><strong>{{.Name}}</strong></span>
              <span class="muted">{{.Saved}} / {{.Target}} · {{.Pct}}%</span>
            </div>
            <progress max="100" value="{{.Width}}" aria-label="{{.Name}} progress"></progress>
            <div class="note" style="margin-top:4px">Left {{.Remaining}}{{if .Due}} · due {{.Due}}{{end}}</div>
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
    <table class="tx-table">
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

const reportsPage = `{{define "content"}}
<main>
  <div class="page-head">
    <div>
      <h1>Yearly reports</h1>
      <p class="sub">Annual summaries and downloadable PDF reports.</p>
    </div>
  </div>

  {{if .Error}}<div class="alert">{{.Error}}</div>{{end}}

  <div class="report-controls">
    <form class="month-picker" method="get" action="/reports" aria-label="Choose year">
      <a href="/reports?year={{.PrevYear}}" aria-label="Previous year">Prev</a>
      <input type="number" name="year" value="{{.Year}}" min="1900" max="9999" inputmode="numeric" aria-label="Year">
      <button class="btn" type="submit">Show</button>
      <a href="/reports?year={{.NextYear}}" aria-label="Next year">Next</a>
    </form>
    <a class="btn" href="/reports/yearly.pdf?year={{.Year}}" download>Download {{.Year}} PDF</a>
  </div>

  <section class="cards four" aria-label="{{.Year}} summary">
    <div class="card">
      <p class="eyebrow">Income · {{.Year}}</p>
      <div class="metric small pos">{{.Income}}</div>
      <p class="note">Money in this year</p>
    </div>
    <div class="card">
      <p class="eyebrow">Expenses · {{.Year}}</p>
      <div class="metric small">{{.Expenses}}</div>
      <p class="note">Money out this year</p>
    </div>
    <div class="card">
      <p class="eyebrow">Net · {{.Year}}</p>
      <div class="metric small {{.NetClass}}">{{.Net}}</div>
      <p class="note">{{if .HasIncome}}Savings {{.SavingsRate}}% of income{{else}}No income recorded{{end}}</p>
    </div>
    <div class="card hero">
      <p class="eyebrow">Net worth</p>
      <div class="metric small">{{.NetWorth}}</div>
      <p class="note">Assets {{.Assets}} · Liabilities {{.Liabilities}}</p>
    </div>
  </section>

  <section class="card panel">
    <div class="panel-head">
      <h2>Monthly breakdown</h2>
      <span class="muted">{{.Year}} · 12 months</span>
    </div>
    <div class="table-wrap">
    <table class="report-table">
      <thead><tr><th>Month</th><th class="num">Income</th><th class="num">Expenses</th><th class="num">Net</th><th class="num">Savings</th><th class="num">Download</th></tr></thead>
      <tbody>
      {{range .Months}}
        <tr>
          <td><a href="/?month={{.Month}}">{{.Label}}</a></td>
          <td class="num pos">{{.Income}}</td>
          <td class="num">{{.Expenses}}</td>
          <td class="num {{.NetClass}}">{{.Net}}</td>
          <td class="num muted">{{.Savings}}</td>
          <td class="num"><a class="table-link" href="/reports/monthly.pdf?month={{.Month}}" download aria-label="Download {{.Label}} {{$.Year}} PDF">PDF</a></td>
        </tr>
      {{end}}
      </tbody>
    </table>
    </div>
  </section>

  <div class="grid2">
    <section class="card panel">
      <div class="panel-head">
        <h2>Spending by category</h2>
        <span class="muted">{{.Year}}</span>
      </div>
      {{if .Spending}}
        {{range .Spending}}
        <div class="bar-row">
          <span>{{.Name}}</span>
          <progress max="100" value="{{.Width}}" aria-label="{{.Name}} share"></progress>
          <span><strong>{{.Total}}</strong> <span class="muted">{{.Share}}</span></span>
        </div>
        {{end}}
      {{else}}<p class="empty">No spending recorded this year.</p>{{end}}
    </section>
    <section class="card panel">
      <div class="panel-head">
        <h2>Income by category</h2>
        <span class="muted">{{.Year}}</span>
      </div>
      {{if .IncomeCats}}
        {{range .IncomeCats}}
        <div class="bar-row">
          <span>{{.Name}}</span>
          <progress max="100" value="{{.Width}}" aria-label="{{.Name}} share"></progress>
          <span><strong>{{.Total}}</strong> <span class="muted">{{.Share}}</span></span>
        </div>
        {{end}}
      {{else}}<p class="empty">No income recorded this year.</p>{{end}}
    </section>
  </div>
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
