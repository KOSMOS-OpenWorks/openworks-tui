package main

import (
	"fmt"
	"os"

	"codeberg.org/kosmos-openworks/openworks-tui/internal/api"
	"codeberg.org/kosmos-openworks/openworks-tui/internal/ui"
	tea "github.com/charmbracelet/bubbletea"
)

func main() {
	url := os.Getenv("OPENWORKS_URL")
	user := os.Getenv("OPENWORKS_USER")
	token := os.Getenv("OPENWORKS_TOKEN")

	if url == "" || user == "" || token == "" {
		fmt.Fprintln(os.Stderr, "Usage: set OPENWORKS_URL, OPENWORKS_USER, OPENWORKS_TOKEN")
		fmt.Fprintln(os.Stderr, "")
		fmt.Fprintln(os.Stderr, "Example:")
		fmt.Fprintln(os.Stderr, "  export OPENWORKS_URL=https://cloud.xwork.cloud")
		fmt.Fprintln(os.Stderr, "  export OPENWORKS_USER=flash")
		fmt.Fprintln(os.Stderr, "  export OPENWORKS_TOKEN='submitter shimmy kerchief vixen dizziness plaster'")
		fmt.Fprintln(os.Stderr, "  openworks-tui")
		os.Exit(1)
	}

	client := api.NewClient(url, user, token)
	model := ui.NewModel(client)

	p := tea.NewProgram(model, tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
