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
			fmt.Println("No adapters registered.")
			return
		}

		// Format output as a table
		w := tabwriter.NewWriter(os.Stdout, 0, 0, 3, ' ', 0)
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
		scheme := strings.TrimSuffix(args[0], "://")
		info, ok := adapter.GetAdapterInfo(scheme)
		if !ok {
			fmt.Printf("Error: Adapter '%s' not found.\n", scheme)
			os.Exit(1)
		}

		fmt.Printf("\n%s Adapter\n", info.Name)
		fmt.Println(strings.Repeat("-", len(info.Name)+8))
		fmt.Printf("Roles: %s\n\n", strings.Join(info.Roles, ", "))

		if info.SourceCaps != nil {
			fmt.Println("Source Capabilities:")
			fmt.Printf("  - Schema Discovery: %v\n", boolYesNo(info.SourceCaps.HasSchema))
			fmt.Printf("  - Dependency Detection: %v\n", boolYesNo(info.SourceCaps.HasDependencies))
			fmt.Printf("  - Cursor Support: %v\n", boolYesNo(info.SourceCaps.SupportsCursors))
			fmt.Printf("  - Parallel Read: %v\n", boolYesNo(info.SourceCaps.SupportsParallelRead))
			fmt.Println("")
		}

		if info.DestCaps != nil {
			fmt.Println("Destination Capabilities:")
			fmt.Printf("  - Requires Schema: %v\n", boolYesNo(info.DestCaps.RequiresSchema))
			fmt.Printf("  - Transactions: %v\n", boolYesNo(info.DestCaps.SupportsTransactions))
			fmt.Printf("  - Bulk Insert: %v\n", boolYesNo(info.DestCaps.SupportsBulkInsert))
			fmt.Printf("  - Upsert: %v\n", boolYesNo(info.DestCaps.SupportsUpsert))
			fmt.Printf("  - Schema Creation: %v\n", boolYesNo(info.DestCaps.SupportsSchemaCreation))
			fmt.Println("")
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