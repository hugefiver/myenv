package ui

func helpFor(t tab, mode string) string {
	if mode == "search" {
		return "type to filter  enter apply  esc cancel"
	}
	if mode == "dns" {
		return "type domain  tab switch type  enter query  esc close"
	}
	switch t {
	case tabGroups:
		return "tab/h/l pane  ↑↓ move  enter pick  u unfix  t test  T auto  s sort  f hide-to  / search  g GLOBAL  H hidden  r refresh  q quit"
	case tabProxies:
		return "↑↓ move  d/t test  / search  s sort  u update  U update all  H healthcheck  r refresh  1-8 tabs  q quit"
	case tabConns:
		if mode == "confirm" {
			return "y/X close all  f close filtered  esc cancel"
		}
		return "↑↓ move  enter detail  p/space pause  / filter  s sort  x close  X close all  g/G top/bottom  r retry  1-8 tabs  q quit"
	case tabRules:
		if mode == "providers" {
			return "tab rules  ↑↓ move  / search  u update  U update all  D dns query  r refresh  1-8 tabs  q quit"
		}
		return "tab providers  ↑↓ move  / search  D dns query  r refresh  1-8 tabs  q quit"
	case tabLogs:
		return "↑↓/pg scroll  / filter  l level  a autoscroll  c clear  g bottom  r retry  1-8 tabs  q quit"
	case tabTraffic:
		return "r retry  1-8 tabs  q quit"
	case tabProfiles:
		switch mode {
		case "import":
			return "enter import  esc cancel"
		case "rename":
			return "enter save  esc cancel"
		case "setting-edit":
			return "enter save (empty clears)  esc cancel"
		case "confirm":
			return "y/d confirm delete  esc cancel"
		case "preview":
			return "↑↓/pg scroll  enter apply profile  esc/v close"
		case "overrides":
			return "tab settings  n merge  N script  i import  space enable  g global  b bind  [/] order  e edit  r rename  d del  v preview  A apply"
		case "settings":
			return "tab profiles  ↑↓ move  enter/space edit/cycle  x clear  C reset all  g global/profile  v preview  A apply"
		}
		return "tab/o overrides  s/S settings  v preview  i import  enter apply  r rename  e edit  d del  R refresh  1-8 tabs  q quit"
	case tabConfig:
		return "m mode  t tun  k stack  u unified  i ipv6  a lan  s sniff  c tcp  l level  f fakeip  d dns  D query  g geo  r refresh  q quit"
	}
	return "1-8 tabs  q quit"
}
