package ui

import "fmt"

// RecordSink receives the original fields of a list before terminal column widths are applied.
type RecordSink func(title string, headers []string, rows [][]string)

func recordLayout(sinks []RecordSink) RecordSink {
	if len(sinks) > 0 {
		return sinks[0]
	}
	return nil
}

func (sink RecordSink) field(width int, field [2]string) string {
	if sink != nil {
		return field[0] + ": " + field[1]
	}
	return fmt.Sprintf("%-*s%s", width, field[0], field[1])
}

func (sink RecordSink) table(title string, headers []string, rows [][]string, align int) string {
	if sink != nil {
		sink(title, headers, rows)
		return ""
	}
	return plainTable(headers, rows, align)
}
