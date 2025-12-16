// internal/cli/adapters.go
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
			fmt.Fprintln(cmd.OutOrStdout(), "No adapters registered.")
			return
		}

		// Format output as a table using the command's output stream
		w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 3, ' ', 0)
		fmt.Fprintln(w, "SCHEME\tNAME\tROLES")
		fmt.Fprintln(w, "------\t----\t-----")

		for _, info := range infos {
			roles := strings.Join(info.Roles, ", ")
			fmt.Fprintf(w, "%s\t%s\t%s\n", info.Scheme+"://", info.Name, roles)
		}
		w.Flush()
	},
}

var adaptersInfoCmd = &cobra.Command{
	Use:   "info [scheme]",
	Short: "Show details for a specific adapter",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		out := cmd.OutOrStdout()
		scheme := strings.TrimSuffix(args[0], "://")
		info, ok := adapter.GetAdapterInfo(scheme)
		if !ok {
			fmt.Fprintf(out, "Error: Adapter '%s' not found.\n", scheme)
			os.Exit(1)
		}

		fmt.Fprintf(out, "\n%s Adapter\n", info.Name)
		fmt.Fprintln(out, strings.Repeat("-", len(info.Name)+8))
		fmt.Fprintf(out, "Roles: %s\n\n", strings.Join(info.Roles, ", "))

		if info.SourceCaps != nil {
			fmt.Fprintln(out, "Source Capabilities:")
			fmt.Fprintf(out, "  - Schema Discovery: %v\n", boolYesNo(info.SourceCaps.HasSchema))
			fmt.Fprintf(out, "  - Dependency Detection: %v\n", boolYesNo(info.SourceCaps.HasDependencies))
			fmt.Fprintf(out, "  - Cursor Support: %v\n", boolYesNo(info.SourceCaps.SupportsCursors))
			fmt.Fprintf(out, "  - Parallel Read: %v\n", boolYesNo(info.SourceCaps.SupportsParallelRead))
			fmt.Fprintln(out, "")
		}

		if info.DestCaps != nil {
			fmt.Fprintln(out, "Destination Capabilities:")
			fmt.Fprintf(out, "  - Requires Schema: %v\n", boolYesNo(info.DestCaps.RequiresSchema))
			fmt.Fprintf(out, "  - Transactions: %v\n", boolYesNo(info.DestCaps.SupportsTransactions))
			fmt.Fprintf(out, "  - Bulk Insert: %v\n", boolYesNo(info.DestCaps.SupportsBulkInsert))
			fmt.Fprintf(out, "  - Upsert: %v\n", boolYesNo(info.DestCaps.SupportsUpsert))
			fmt.Fprintf(out, "  - Schema Creation: %v\n", boolYesNo(info.DestCaps.SupportsSchemaCreation))
			fmt.Fprintln(out, "")
		}
	},
}

func init() {
	rootCmd.AddCommand(adaptersCmd)
	adaptersCmd.AddCommand(adaptersInfoCmd)
}

func boolYesNo(b bool) string {
	if b {
		return "Yes"
	}
	return "No"
}