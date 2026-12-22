package finglish

import (
	"strings"
	"testing"
)

func TestConvert(t *testing.T) {
	tests := []struct{ name, input, want string }{
		{"plain Finglish", "Salam, khoobi?", "سلام, خوبی?"},
		{"legacy prefix", " FA: SalaAm khObi ", "سلام خوبی"},
		{"one word", "Salam", "سلام"},
		{"no known words", "can you check Kubernetes?", ""},
		{"protected content", "salam @salam ~khoobi #farda salam@example.com https://example.com/salam www.salam.test salam.test k8s farda", "سلام @salam ~khoobi #farda salam@example.com https://example.com/salam www.salam.test salam.test k8s فردا"},
		{"existing Persian", "سلام دنیا", ""},
		{"mixed Persian and Finglish", "salam دنیا", "سلام دنیا"},
		{"plain markdown formatting", "**salam**\nkhoobi?", "**سلام**\nخوبی?"},
		{"inline code ignored", "salam `khoobi`", ""},
		{"markdown link ignored", "salam [khoobi](https://example.com)", ""},
		{"limited body size", "salam " + strings.Repeat("a", MaxMessageRunes), ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := Convert(tt.input)
			if got != tt.want || ok != (tt.want != "") {
				t.Fatalf("got (%q, %t); want %q", got, ok, tt.want)
			}
		})
	}
}

func TestQuietMentions(t *testing.T) {
	input := "سلام @channel @here @salam salam@example.com https://example.com/@salam"
	want := "سلام @\u200bchannel @\u200bhere @\u200bsalam salam@example.com https://example.com/@salam"
	if got := QuietMentions(input); got != want {
		t.Fatalf("got %q; want %q", got, want)
	}
}
