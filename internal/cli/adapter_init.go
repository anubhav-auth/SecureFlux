package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"text/template"

	"github.com/spf13/cobra"
)

// Embedded templates to ensure single-binary portability.
// These match the structure defined in Step 2.

const sourceTmpl = `package {{.PackageName}}

import (
	"context"
	
	"github.com/anubhav-auth/synq/internal/adapter"
	"github.com/anubhav-auth/synq/internal/types"
)

type {{.Name}}Source struct {
	// Add client/connection fields here
}

// New{{.Name}}Source creates a new source instance.
func New{{.Name}}Source(cfg adapter.AdapterConfig) (adapter.SourceAdapter, error) {
	s := &{{.Name}}Source{}
	if err := s.Connect(context.Background(), cfg); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *{{.Name}}Source) Connect(ctx context.Context, cfg adapter.AdapterConfig) error {
	return nil
}

func (s *{{.Name}}Source) Close() error {
	return nil
}

func (s *{{.Name}}Source) DiscoverResources(ctx context.Context) ([]types.Resource, error) {
	return []types.Resource{}, nil
}

func (s *{{.Name}}Source) GetResourceSchema(ctx context.Context, resource string) (*types.Schema, error) {
	return nil, nil
}

func (s *{{.Name}}Source) GetDependencies(ctx context.Context) ([]types.Dependency, error) {
	return nil, nil
}

// AUDIT FIX: template must match SourceAdapter exactly — the generated
// StreamBatches previously omitted lastPK, so scaffolded adapters did not
// compile. Also implements EstimateResourceSize (interface requirement).
func (s *{{.Name}}Source) StreamBatches(ctx context.Context, resource string, batchSize int, lastPK interface{}) (<-chan *types.GenericBatch, error) {
	out := make(chan *types.GenericBatch)
	go func() {
		defer close(out)
	}()
	return out, nil
}

func (s *{{.Name}}Source) EstimateResourceSize(ctx context.Context, resource string) (*adapter.ResourceEstimate, error) {
	return &adapter.ResourceEstimate{}, nil
}

func (s *{{.Name}}Source) Capabilities() adapter.SourceCapabilities {
	return adapter.SourceCapabilities{}
}
`

const destTmpl = `package {{.PackageName}}

import (
	"context"
	
	"github.com/anubhav-auth/synq/internal/adapter"
	"github.com/anubhav-auth/synq/internal/types"
)

type {{.Name}}Destination struct {
	// Add client fields
}

// New{{.Name}}Destination creates a new destination instance.
func New{{.Name}}Destination(cfg adapter.AdapterConfig) (adapter.DestinationAdapter, error) {
	d := &{{.Name}}Destination{}
	if err := d.Connect(context.Background(), cfg); err != nil {
		return nil, err
	}
	return d, nil
}

func (d *{{.Name}}Destination) Connect(ctx context.Context, cfg adapter.AdapterConfig) error {
	return nil
}

func (d *{{.Name}}Destination) Close() error {
	return nil
}

func (d *{{.Name}}Destination) ValidateResource(ctx context.Context, resource string, schema *types.Schema) error {
	return nil
}

func (d *{{.Name}}Destination) PrepareResource(ctx context.Context, resource string, schema *types.Schema) error {
	return nil
}

func (d *{{.Name}}Destination) WriteBatch(ctx context.Context, batch types.GenericBatch) (*adapter.WriteResult, error) {
	return &adapter.WriteResult{RowsWritten: int64(len(batch.Records))}, nil
}

func (d *{{.Name}}Destination) Commit(ctx context.Context) error {
	return nil
}

func (d *{{.Name}}Destination) Capabilities() adapter.DestinationCapabilities {
	return adapter.DestinationCapabilities{}
}
`

type AdapterData struct {
	Name        string
	PackageName string
}

var adapterInitCmd = &cobra.Command{
	Use:   "init [name]",
	Short: "Scaffold a new adapter",
	Long:  `Generates a new directory with source and destination adapter boilerplates matching the Synq interface.`,
	Args:  cobra.ExactArgs(1),
	Example: `  synq adapter init redis
  synq adapter init snowflake`,
	Run: func(cmd *cobra.Command, args []string) {
		name := args[0]
		pkgName := strings.ToLower(name)
		
		// Create directory: ./<name>-adapter
		outDir := filepath.Join(".", pkgName+"-adapter")
		if err := os.MkdirAll(outDir, 0755); err != nil {
			fmt.Printf("Error creating directory: %v\n", err)
			return
		}

		data := AdapterData{
			Name:        strings.Title(name), // e.g. "Redis"
			PackageName: pkgName,             // e.g. "redis"
		}

		// Generate Source
		writeTemplate(filepath.Join(outDir, "source.go"), sourceTmpl, data)
		// Generate Destination
		writeTemplate(filepath.Join(outDir, "destination.go"), destTmpl, data)

		fmt.Printf("✅ Created adapter scaffold in %s/\n", outDir)
		fmt.Println("  |-- source.go")
		fmt.Println("  |-- destination.go")
		fmt.Println("\nNext steps:")
		fmt.Printf("  1. Implement Connect() in %s/source.go\n", outDir)
		fmt.Printf("  2. Implement WriteBatch() in %s/destination.go\n", outDir)
		fmt.Println("  3. Register your new adapter in internal/adapter/registry.go")
	},
}

func writeTemplate(path, tmplStr string, data interface{}) {
	f, err := os.Create(path)
	if err != nil {
		fmt.Printf("Error creating file %s: %v\n", path, err)
		return
	}
	defer f.Close()

	tmpl, err := template.New("adapter").Parse(tmplStr)
	if err != nil {
		fmt.Printf("Error parsing template: %v\n", err)
		return
	}
	
	if err := tmpl.Execute(f, data); err != nil {
		fmt.Printf("Error executing template: %v\n", err)
	}
}

func init() {
	// Attach 'init' as a subcommand of 'adapters'
	// Usage: synq adapters init <name>
	// Note: 'adaptersCmd' is defined in internal/cli/adapters.go
	if adaptersCmd != nil {
		adaptersCmd.AddCommand(adapterInitCmd)
	}
}