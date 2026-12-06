package ui

import (
	"errors"
	"strings"

	tea "charm.land/bubbletea/v2"
)

func appendKeyRunes(input string, key tea.KeyPressMsg) string {
	if key.Text == "" {
		return input
	}
	return input + key.Text
}

func removeLastRune(input string) string {
	runes := []rune(input)
	if len(runes) == 0 {
		return ""
	}
	return string(runes[:len(runes)-1])
}

func normalizeSingleInput(input string) (string, error) {
	input = strings.TrimSpace(input)
	if input == "" {
		return "", errors.New("profile source is empty")
	}
	if strings.ContainsAny(input, "\r\n") {
		return "", errors.New("profile source must be a single line")
	}
	return input, nil
}
