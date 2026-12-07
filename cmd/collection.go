package cmd

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/jniltinho/reqfire/internal/model"
	"github.com/jniltinho/reqfire/internal/service"
)

func init() {
	c := &cobra.Command{
		Use:   "collection",
		Short: "API client collections: list, run once (a functional smoke check), import and export",
	}

	c.AddCommand(&cobra.Command{
		Use:   "list",
		Short: "List the collections",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			api, err := openClientAPI()
			if err != nil {
				return err
			}
			cs, err := api.collections()
			if err != nil {
				return err
			}
			if jsonOut {
				return printJSON(cs)
			}
			w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
			fmt.Fprintln(w, "ID\tNAME\tREQUESTS\tUPDATED")
			for _, x := range cs {
				fmt.Fprintf(w, "%d\t%s\t%d\t%s\n", x.ID, x.Name, x.Requests, x.UpdatedAt.Format("2006-01-02 15:04"))
			}
			return w.Flush()
		},
	})

	var env, session string
	var stopOnFailure bool
	run := &cobra.Command{
		Use:   "run NAME[/FOLDER/...]",
		Short: "Send each request of a collection or folder once, in order; exit 1 when a check fails",
		Long: `Send each request of a collection (or of one of its folders) once, one after another, and print each status,
time and check. Captures fill the environment for the next requests. The exit code is 0 when every request answered
and every check passed, 1 otherwise: use it as a smoke check before a load run. This is not a load test.`,
		Example: `  reqfire collection run Shop --env staging
  reqfire collection run "Shop/Users" --env staging --stop-on-failure`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, a []string) error {
			api, err := openClientAPI()
			if err != nil {
				return err
			}
			id, err := findCollectionItem(api, a[0])
			if err != nil {
				return err
			}
			in := service.CollRunInput{ItemID: id, SessionID: session, StopOnFailure: stopOnFailure}
			if env != "" {
				if in.EnvID, err = api.envID(env); err != nil {
					return err
				}
			}
			v, err := api.runStart(in)
			if err != nil {
				return err
			}
			ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
			defer stop()
			out := cmd.OutOrStdout()
			if !jsonOut {
				fmt.Fprintf(out, "Running %s: %d requests, once each\n\n", v.Name, v.Total)
			}
			final, err := api.runExec(ctx, v.ID, func(st service.RunStep) {
				if !jsonOut {
					printRunStep(out, st)
				}
			})
			if err != nil {
				return err
			}
			if jsonOut {
				if err := printJSON(final); err != nil {
					return err
				}
			} else {
				fmt.Fprintf(out, "\n%d of %d sent · %d passed · %d failed · %s\n", final.Done, final.Total, final.Passed, final.Failed, final.Status)
				if final.Note != "" {
					fmt.Fprintln(out, final.Note)
				}
			}
			if final.Failed > 0 || final.Done < final.Total {
				return exitCode{code: 1}
			}
			return nil
		},
	}
	run.Flags().StringVarP(&env, "env", "e", "", "the environment to resolve {{variables}} from (captures write to it)")
	run.Flags().StringVar(&session, "session", "", "keep cookies between the requests under this name")
	run.Flags().BoolVar(&stopOnFailure, "stop-on-failure", false, "stop at the first failed request")
	c.AddCommand(run)

	var format, into string
	imp := &cobra.Command{
		Use:   "import FILE",
		Short: "Import cURL or HTTPie commands, a Postman v2.1, OpenAPI 3 or Hoppscotch file (- reads stdin)",
		Long: `Import requests into a new collection (or into --into). Scripts are never run (they are listed in the report),
remote $ref are not fetched, and files of upload fields must be attached again. Files up to 10 MiB.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, a []string) error {
			var b []byte
			var err error
			if a[0] == "-" {
				b, err = io.ReadAll(io.LimitReader(os.Stdin, 11<<20))
			} else {
				b, err = os.ReadFile(a[0])
			}
			if err != nil {
				return err
			}
			api, err := openClientAPI()
			if err != nil {
				return err
			}
			f := strings.ToLower(strings.TrimSpace(format))
			if f == "auto" {
				f = "" // detected from the content
			}
			in := service.ClientImportInput{Format: f, Text: string(b)}
			if into != "" {
				if in.CollectionID, err = findCollectionItem(api, into); err != nil {
					return err
				}
			}
			res, err := api.importText(in)
			if err != nil {
				return err
			}
			if jsonOut {
				return printJSON(res)
			}
			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "Imported %d requests (%s) into collection %d\n", res.Requests, res.Format, res.CollectionID)
			if len(res.Environments) > 0 {
				fmt.Fprintf(out, "Environments: %s\n", strings.Join(res.Environments, ", "))
			}
			for _, r := range res.Report {
				fmt.Fprintln(out, "  -", r)
			}
			return nil
		},
	}
	imp.Flags().StringVar(&format, "format", "auto", "auto, curl, httpie, postman, openapi or hoppscotch")
	imp.Flags().StringVar(&into, "into", "", "add to this collection instead of creating one")
	c.AddCommand(imp)

	var exFormat, output string
	ex := &cobra.Command{
		Use:   "export NAME",
		Short: "Export a collection as Postman v2.1 or Hoppscotch JSON (secrets are left out)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, a []string) error {
			api, err := openClientAPI()
			if err != nil {
				return err
			}
			id, err := findCollectionItem(api, a[0])
			if err != nil {
				return err
			}
			b, err := api.export(id, exFormat)
			if err != nil {
				return err
			}
			if output == "" || output == "-" {
				_, err = cmd.OutOrStdout().Write(b)
				return err
			}
			if output == "." {
				output = exportName(a[0], exFormat)
			}
			if err := os.WriteFile(output, b, 0o600); err != nil {
				return err
			}
			fmt.Fprintln(cmd.ErrOrStderr(), "written:", output)
			return nil
		},
	}
	ex.Flags().StringVar(&exFormat, "format", "postman", "postman or hoppscotch")
	ex.Flags().StringVarP(&output, "output", "o", "", "write to this file (. names it after the collection; default stdout)")
	c.AddCommand(ex)

	root.AddCommand(c)
}

// findCollectionItem finds "Collection" or "Collection/Folder/Sub" by name (exact first, then ignoring case).
func findCollectionItem(api clientAPI, path string) (uint, error) {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	cs, err := api.collections()
	if err != nil {
		return 0, err
	}
	pick := func(names []service.ItemView, want string) *service.ItemView {
		var hit *service.ItemView
		for i := range names {
			if names[i].Name == want {
				if hit != nil {
					return &service.ItemView{} // two of the same name: ambiguous
				}
				hit = &names[i]
			}
		}
		if hit != nil {
			return hit
		}
		for i := range names {
			if strings.EqualFold(names[i].Name, want) {
				return &names[i]
			}
		}
		return nil
	}
	if n, err := strconv.ParseUint(parts[0], 10, 64); err == nil && len(parts) == 1 {
		for _, c := range cs {
			if c.ID == uint(n) {
				return c.ID, nil
			}
		}
	}
	coll := pick(cs, parts[0])
	if coll != nil && coll.ID == 0 {
		return 0, fmt.Errorf("two collections are named %q: use the id from `collection list`", parts[0])
	}
	if coll == nil {
		var names []string
		for _, c := range cs {
			names = append(names, c.Name)
		}
		if len(names) == 0 {
			return 0, fmt.Errorf("no collection %q: there is none yet", parts[0])
		}
		return 0, fmt.Errorf("no collection %q (there are: %s)", parts[0], strings.Join(names, ", "))
	}
	if len(parts) == 1 {
		return coll.ID, nil
	}
	tree, err := api.tree(coll.ID)
	if err != nil {
		return 0, err
	}
	cur := coll.ID
	for _, name := range parts[1:] {
		var kids []service.ItemView
		for _, x := range tree {
			if x.ParentID != nil && *x.ParentID == cur && x.Kind == model.ItemFolder {
				kids = append(kids, x)
			}
		}
		f := pick(kids, name)
		if f != nil && f.ID == 0 {
			return 0, fmt.Errorf("two folders are named %q in %s", name, path)
		}
		if f == nil {
			return 0, fmt.Errorf("no folder %q in %s", name, path)
		}
		cur = f.ID
	}
	return cur, nil
}

func printRunStep(w io.Writer, st service.RunStep) {
	mark, status := "✓", fmt.Sprint(st.Status)
	if !st.Passed {
		mark = "✗"
	}
	if st.Status == 0 {
		status = "---"
	}
	fmt.Fprintf(w, "%s %3d. %-3s %8.1f ms  %-6s %s  %s\n", mark, st.Index+1, status, st.DurationMS, st.Method, st.URL, st.Name)
	for _, c := range st.Checks {
		if !c.Passed {
			fmt.Fprintf(w, "        check %s %s %s %s failed: %s\n", c.Check.Kind, c.Check.Path, c.Check.Op, c.Check.Value, c.Reason)
		}
	}
	for _, c := range st.Captures {
		if !c.Found {
			fmt.Fprintf(w, "        capture %s found nothing\n", c.Capture.Var)
		}
	}
	if st.Error != "" {
		fmt.Fprintf(w, "        %s\n", st.Error)
	}
}
