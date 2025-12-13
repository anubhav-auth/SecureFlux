package cli

import (
	"fmt"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/anubhav-auth/synq/internal/adapter"
	"github.com/spf13/cobra"
)

var adaptersCmd = &cobra.Command{
	Use:   "adapters",
	Short: "List available database adapters",
	Long:  `Display a list of all registered database adapters, their supported schemes, and roles (source/destination).`,
	Run: func(cmd *cobra.Command, args []string) {
		infos := adapter.ListAdapters()

		if len(infos) == 0 {
			fmt.Println("No adapters registered.")
			return
		}

		// Format output as a table
		w := tabwriter.NewWriter(os.Stdout, 0, 0, 3, ' ', 0)
		fmt.Fprintln(w, "SCHEME\tNAME\tROLES\tDESCRIPTION")
		fmt.Fprintln(w, "------\t----\t-----\t-----------")

		for _, info := range infos {
			roles := strings.Join(info.Roles, ", ")
			// Default description if empty
			desc := info.Description
			if desc == "" {
				desc = "-"
			}
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", info.Scheme+"://", info.Name, roles, desc)
		}
		w.Flush()
	},
}

func init() {
	rootCmd.AddCommand(adaptersCmd)
}