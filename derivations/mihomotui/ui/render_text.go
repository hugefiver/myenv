package ui

import (
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"

	"mihomotui/internal/termtext"
)

type textSegment struct {
	style lipgloss.Style
	text  string
}

func segment(style lipgloss.Style, text string) textSegment {
	return textSegment{style: style, text: text}
}

// fitSegmentWidth truncates input so it fits within limit terminal cells under
// both termtext and lipgloss width calculations, preventing unexpected wrapping.
func fitSegmentWidth(input string, limit int) (string, int) {
	if limit <= 0 {
		return "", 0
	}
	text := termtext.Truncate(input, limit)
	if text == "" {
		return "", 0
	}
	w := max(termtext.Width(text), lipgloss.Width(text))
	for shrink := limit - 1; w > limit && shrink > 0; shrink-- {
		text = termtext.Truncate(input, shrink)
		w = max(termtext.Width(text), lipgloss.Width(text))
	}
	if w > limit {
		return "", 0
	}
	return text, w
}

// renderTextLine sanitizes and truncates each unstyled segment before it is
// rendered, keeping the resulting line within width terminal cells.
func renderTextLine(width int, segments ...textSegment) string {
	if width < 0 {
		return ""
	}
	if width == 0 {
		width = 80
	}
	var output strings.Builder
	remaining := width
	for _, part := range segments {
		text, w := fitSegmentWidth(part.text, remaining)
		if text == "" {
			continue
		}
		output.WriteString(part.style.Render(text))
		remaining -= w
	}
	return output.String()
}

// renderHighlightedLine renders a single sanitized line with a uniform
// background color spanning the full width to clearly mark cursor selection.
func renderHighlightedLine(width int, bg color.Color, segments ...textSegment) string {
	if width < 0 {
		return ""
	}
	if width == 0 {
		width = 80
	}
	var output strings.Builder
	remaining := width
	for _, part := range segments {
		text, w := fitSegmentWidth(part.text, remaining)
		if text == "" {
			continue
		}
		output.WriteString(part.style.Background(bg).Render(text))
		remaining -= w
	}
	if remaining > 0 {
		output.WriteString(lipgloss.NewStyle().Background(bg).Render(strings.Repeat(" ", remaining)))
	}
	return output.String()
}

// fitLines removes a trailing newline and clamps content to at most maxLines
// lines so inner views cannot vertically overflow their bordered frame.
func fitLines(content string, maxLines int) string {
	if maxLines <= 0 {
		return ""
	}
	content = strings.TrimSuffix(content, "\n")
	lines := strings.Split(content, "\n")
	if len(lines) > maxLines {
		lines = lines[:maxLines]
	}
	return strings.Join(lines, "\n")
}
