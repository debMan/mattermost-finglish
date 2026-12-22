package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/debman/mattermost-finglish/internal/finglish"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: finglish <Finglish text>")
		os.Exit(2)
	}
	if out, ok := finglish.Convert(strings.Join(os.Args[1:], " ")); ok {
		fmt.Println(out)
		return
	}
	fmt.Fprintln(os.Stderr, "no supported Finglish words found (or input contains code/unsupported Markdown)")
	os.Exit(1)
}
