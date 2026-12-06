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
		if mode == "import" {
			return "enter import  esc cancel"
		}
		if mode == "rename" {
			return "enter save name  esc cancel"
		}
		if mode == "confirm" {
			return "y/d confirm delete  esc cancel"
		}
		return "i import  enter apply  r rename  e edit  d delete  R refresh URL  ↑↓ move  1-8 tabs  q quit"
	case tabConfig:
		return "m mode  t tun  k stack  u unified  i ipv6  a lan  s sniff  c tcp  l level  f fakeip  d dns  D query  g geo  r refresh  q quit"
	}
	return "1-8 tabs  q quit"
}
