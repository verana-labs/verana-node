package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"text/tabwriter"
	"time"

	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"

	"github.com/verana-labs/verana-node/testharness/journeys"
	"github.com/verana-labs/verana-node/testharness/lib"
)

// builtins are the journeys of the scaffold; a journey file that registers the same id replaces its entry.
var builtins = []journeys.Journey{
	{ID: 1, Area: "co", Name: "Create Corporation (Corp A) and bootstrap delegate authorization", Run: journeys.RunCorpCreateJourney, Needs: []string{lib.PlatformNeedFees}},
	{ID: 2, Area: "co", Name: "Update Corporation and corporation queries", Run: journeys.RunCorpQueriesJourney},
	{ID: 3, Area: "gf", Name: "Corporation governance framework: add documents, increase version, queries", Run: journeys.RunCorpCGFJourney, Needs: []string{lib.PlatformNeedFees}},
	{ID: 4, Area: "co", Name: "Create Corporation with a VS account, sponsorship and Set Sponsor", Run: journeys.RunCorpSponsorshipJourney, Needs: []string{lib.PlatformNeedFees}},
	{ID: 20, Area: "ec", Name: "Create Ecosystem (ec-alpha) and ecosystem queries", Run: journeys.RunEcosystemCreateJourney},
	{ID: 21, Area: "ec", Name: "Ecosystem governance framework: add documents", Run: journeys.RunEcGFAddGFDJourney},
	{ID: 22, Area: "ec", Name: "Ecosystem governance framework: increase the active version", Run: journeys.RunEcGFIncreaseGFVJourney},
	{ID: 23, Area: "ec", Name: "Update Ecosystem", Run: journeys.RunEcosystemUpdateJourney},
	{ID: 24, Area: "ec", Name: "Archive and unarchive an ecosystem", Run: journeys.RunEcosystemArchiveJourney},
	{ID: 25, Area: "ec", Name: "Ecosystem and governance framework queries", Run: journeys.RunEcosystemQueriesJourney},
	{ID: 26, Area: "gf", Name: "Governance framework acceptance by corporations and delegates", Run: journeys.RunGFAcceptanceJourney, Needs: []string{lib.PlatformNeedCouncil, lib.PlatformNeedLocal}},
	{ID: 30, Area: "vs", Name: "Verifiable services and VS account authorization", Run: journeys.RunVerifiableServicesJourney, Needs: []string{lib.PlatformNeedFees}},
	{ID: 101, Area: "ec", Name: "Ecosystem delegate authorization setup: corporation and funds", Run: journeys.RunEcosystemAuthzSetupJourney},
	{ID: 102, Area: "ec", Name: "Ecosystem operations with delegate authorization (refused, then allowed)", Run: journeys.RunEcosystemAuthzOperationsJourney},
	{ID: 110, Area: "de", Name: "AUTHZ-CHECK-5: delegable message from an unregistered corporation", Run: journeys.RunAuthzCheck5UnregisteredJourney},
	{ID: 201, Area: "cs", Name: "Credential schema delegate authorization setup: corporation and funds", Run: journeys.RunCredentialSchemaAuthzSetupJourney},
	{ID: 202, Area: "cs", Name: "Credential schema operations with delegate authorization (refused, then allowed)", Run: journeys.RunCredentialSchemaAuthzOperationsJourney, Needs: []string{lib.PlatformNeedFees}},
	{ID: 313, Area: "de", Name: "Delegate authorizations: spend limit, fee allowance, revoke", Run: journeys.RunDelegateGrantsJourney, Needs: []string{lib.PlatformNeedFees}},
	{ID: 401, Area: "td", Name: "Network slash, repayment and exclusion of a trust deposit", Run: journeys.RunTrustDepositSlashJourney, Needs: []string{lib.PlatformNeedCouncil}},
	{ID: 501, Area: "di", Name: "Store and Revoke Digest, digest expiry", Run: journeys.RunDigestsJourney, Needs: []string{lib.PlatformNeedFees}},
	{ID: 601, Area: "xr", Name: "Exchange rates: council, feeder, Get Price", Run: journeys.RunExchangeRatesJourney, Needs: []string{lib.PlatformNeedCouncil}},
	{ID: 701, Area: "ac", Name: "Root accreditations, self-created entries, expiry and revocation", Run: journeys.RunAccreditationsJourney},
	{ID: 702, Area: "ac", Name: "Onboarding: start, withdraw, validate, renew", Run: journeys.RunOnboardingJourney, Needs: []string{lib.PlatformNeedCouncil, lib.PlatformNeedLocal}},
	{ID: 703, Area: "ac", Name: "Trigger Resolver, participation slash and exclusion", Run: journeys.RunParticipationSlashJourney},
	{ID: 704, Area: "ac", Name: "Credential issuance and presentation settlement", Run: journeys.RunExchangesJourney},
	{ID: 801, Area: "fees", Name: "Network fees: required fee, fee grants, gas cap, sponsor", Run: journeys.RunNetworkFeesJourney},
	{ID: 901, Area: "ds", Name: "Distribution pool payout at an epoch boundary", Run: journeys.RunDsEpochPayoutJourney, Needs: []string{lib.PlatformNeedCouncil, lib.PlatformNeedShortEpoch, lib.PlatformNeedLocal}},
}

// dependsOn lists the journeys whose results, saved in journey_results/, a journey loads.
var dependsOn = map[int][]int{
	2: {1}, 3: {1}, 20: {1},
	21: {1, 20}, 22: {1, 20}, 23: {1, 20}, 24: {1, 20}, 25: {1, 20},
	102: {101}, 202: {201},
}

// runAfter holds a journey back until the listed journeys of the run are done: 26 activates a new
// network framework version, which the corporations saved by 1, 101 and 201 never accept.
var runAfter = map[int][]int{26: {2, 3, 21, 22, 23, 24, 25, 102, 202}}

func init() {
	for _, j := range builtins {
		if _, ok := journeys.Lookup(j.ID); !ok {
			journeys.Register(j)
		}
	}
}

const (
	statusPass  = "PASS"
	statusKnown = "KNOWN"
	statusSkip  = "SKIP"
	statusFail  = "FAIL"
	statusRun   = "RUN" // --dry-run: would run
)

type result struct {
	ID      int      `json:"id"`
	Area    string   `json:"area"`
	Name    string   `json:"name"`
	Needs   []string `json:"needs,omitempty"`
	Status  string   `json:"status"`
	Seconds float64  `json:"duration_seconds"`
	Reason  string   `json:"reason,omitempty"`
	Passed  int      `json:"passed_checks"`
	Failed  []string `json:"failed_checks,omitempty"`
	Known   []string `json:"known_deviations,omitempty"`
	Fixed   []string `json:"fixed_deviations,omitempty"`
	Retried bool     `json:"retried,omitempty"`
	Log     string   `json:"log,omitempty"`
}

type report struct {
	Harness     string             `json:"harness"`
	Command     string             `json:"command"`
	Started     time.Time          `json:"started"`
	Finished    time.Time          `json:"finished"`
	Seconds     float64            `json:"duration_seconds"`
	Chain       lib.PlatformStatus `json:"chain"`
	FaucetSpent string             `json:"faucet_spent,omitempty"`
	Totals      map[string]int     `json:"totals"`
	Journeys    []result           `json:"journeys"`
}

type options struct {
	areas    []string
	skip     []int
	json     string
	markdown string
	logs     string
	timeout  time.Duration
	force    bool
	dryRun   bool
}

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) == 0 {
		usage(os.Stdout)
		return 2
	}
	switch args[0] {
	case "help", "-h", "--help":
		usage(os.Stdout)
		return 0
	case "list":
		return list(args[1:])
	case "all":
		return runJourneys(args[1:], true)
	default:
		return runJourneys(args, false)
	}
}

func usage(w io.Writer) {
	fmt.Fprint(w, `Usage:
  harness list [--json]                       list the journeys: id, area, needs, name
  harness all [flags]                         run every journey in id order, skipping those whose needs are not met
  harness <id> [<id> ...] [flags]             run these journeys, in this order

Flags of all and <id>:
  --area a,b         all only: run the journeys of these areas (and the journeys they depend on)
  --skip id,id       all only: leave these journeys out
  --json FILE        write the report as JSON
  --markdown FILE    write the summary table as Markdown
  --logs DIR         write the output of each journey to DIR/journey-NNNN.log
  --timeout D        fail a journey that runs longer than D (default 30m, env JOURNEY_TIMEOUT)
  --force            run journeys whose needs are not met
  --dry-run          print what would run or be skipped, and why, without running anything

Statuses: PASS, KNOWN (passed with known deviations of the node from the spec), SKIP, FAIL.
The exit code is 1 when a journey fails, 2 on a usage or configuration error.
Configuration comes from the environment: see README.md.
`)
}

// parseArgs reads flags anywhere among args and returns the other arguments.
func parseArgs(args []string) (options, []string, error) {
	opts := options{timeout: 30 * time.Minute}
	if v := os.Getenv("JOURNEY_TIMEOUT"); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil {
			return opts, nil, fmt.Errorf("JOURNEY_TIMEOUT: %w", err)
		}
		opts.timeout = d
	}
	var rest []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if !strings.HasPrefix(a, "-") {
			rest = append(rest, a)
			continue
		}
		name, value, hasValue := strings.Cut(strings.TrimLeft(a, "-"), "=")
		switch name {
		case "force":
			opts.force = true
			continue
		case "dry-run":
			opts.dryRun = true
			continue
		}
		if !hasValue {
			if i+1 >= len(args) {
				return opts, nil, fmt.Errorf("flag %s needs a value", a)
			}
			i++
			value = args[i]
		}
		switch name {
		case "area":
			for _, s := range strings.Split(value, ",") {
				if s = strings.TrimSpace(s); s != "" {
					opts.areas = append(opts.areas, s)
				}
			}
		case "skip":
			ids, err := parseIDs(strings.Split(value, ","))
			if err != nil {
				return opts, nil, err
			}
			opts.skip = append(opts.skip, ids...)
		case "json":
			opts.json = value
		case "markdown":
			opts.markdown = value
		case "logs":
			opts.logs = value
		case "timeout":
			d, err := time.ParseDuration(value)
			if err != nil {
				return opts, nil, fmt.Errorf("--timeout: %w", err)
			}
			opts.timeout = d
		default:
			return opts, nil, fmt.Errorf("unknown flag %s", a)
		}
	}
	return opts, rest, nil
}

func parseIDs(args []string) ([]int, error) {
	var ids []int
	for _, a := range args {
		if a = strings.TrimSpace(a); a == "" {
			continue
		}
		id, err := strconv.Atoi(a)
		if err != nil {
			return nil, fmt.Errorf("invalid journey id %q", a)
		}
		ids = append(ids, id)
	}
	return ids, nil
}

func list(args []string) int {
	asJSON := slices.Contains(args, "--json") || slices.Contains(args, "-json")
	all := journeys.All()
	if asJSON {
		type entry struct {
			ID        int      `json:"id"`
			Area      string   `json:"area"`
			Name      string   `json:"name"`
			Needs     []string `json:"needs"`
			DependsOn []int    `json:"depends_on,omitempty"`
		}
		out := make([]entry, 0, len(all))
		for _, j := range all {
			out = append(out, entry{ID: j.ID, Area: j.Area, Name: j.Name, Needs: append([]string{}, j.Needs...), DependsOn: dependsOn[j.ID]})
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(out); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 2
		}
		return 0
	}
	tw := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tAREA\tNEEDS\tREUSES\tJOURNEY")
	for _, j := range all {
		fmt.Fprintf(tw, "%d\t%s\t%s\t%s\t%s\n", j.ID, j.Area, orDash(strings.Join(j.Needs, ",")), orDash(joinIDs(dependsOn[j.ID])), j.Name)
	}
	tw.Flush()
	fmt.Printf("\n%d journeys\n", len(all))
	return 0
}

// selectAll picks the journeys of the areas (all when none), adds what they depend on, and orders them.
func selectAll(opts options) []journeys.Journey {
	byID := map[int]journeys.Journey{}
	for _, j := range journeys.All() {
		byID[j.ID] = j
	}
	picked := map[int]bool{}
	var add func(id int)
	add = func(id int) {
		if picked[id] || slices.Contains(opts.skip, id) {
			return
		}
		if _, ok := byID[id]; !ok {
			return
		}
		picked[id] = true
		for _, d := range dependsOn[id] {
			add(d)
		}
	}
	for _, j := range journeys.All() {
		if len(opts.areas) == 0 || slices.Contains(opts.areas, j.Area) {
			add(j.ID)
		}
	}
	var sel []journeys.Journey
	for _, j := range journeys.All() {
		if picked[j.ID] {
			sel = append(sel, j)
		}
	}
	return order(sel)
}

// order applies runAfter to journeys sorted by id.
func order(sel []journeys.Journey) []journeys.Journey {
	held := make([]int, 0, len(runAfter))
	for id := range runAfter {
		held = append(held, id)
	}
	slices.Sort(held)
	for _, id := range held {
		i := slices.IndexFunc(sel, func(j journeys.Journey) bool { return j.ID == id })
		if i < 0 {
			continue
		}
		last := i
		for k, j := range sel {
			if slices.Contains(runAfter[id], j.ID) && k > last {
				last = k
			}
		}
		if last > i {
			j := sel[i]
			sel = slices.Insert(slices.Delete(sel, i, i+1), last, j)
		}
	}
	return sel
}

func runJourneys(args []string, all bool) int {
	opts, rest, err := parseArgs(args)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	var sel []journeys.Journey
	if all {
		if len(rest) > 0 {
			fmt.Fprintf(os.Stderr, "harness all takes no journey ids: %v\n", rest)
			return 2
		}
		sel = selectAll(opts)
	} else {
		if len(opts.areas) > 0 || len(opts.skip) > 0 {
			fmt.Fprintln(os.Stderr, "--area and --skip apply to harness all only")
			return 2
		}
		ids, err := parseIDs(rest)
		if err != nil || len(ids) == 0 {
			if err == nil {
				err = errors.New("no journey id")
			}
			fmt.Fprintln(os.Stderr, err)
			usage(os.Stderr)
			return 2
		}
		for _, id := range ids {
			j, ok := journeys.Lookup(id)
			if !ok {
				fmt.Fprintf(os.Stderr, "unknown journey id %d: see harness list\n", id)
				return 2
			}
			sel = append(sel, j)
		}
	}
	if len(sel) == 0 {
		fmt.Fprintln(os.Stderr, "no journey selected: see harness list")
		return 2
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	client, err := lib.NewClient(ctx, lib.DefaultConfig())
	if err != nil {
		fmt.Fprintf(os.Stderr, "harness: %v\n", err)
		return 2
	}
	status, err := lib.PlatformPrepare(ctx, client)
	if err != nil {
		fmt.Fprintf(os.Stderr, "harness: %v\n", err)
		return 2
	}
	printHeader(status)
	if !opts.dryRun {
		if err := lib.PlatformFundSigner(ctx, client); err != nil {
			fmt.Fprintf(os.Stderr, "harness: %v\n", err)
			return 2
		}
	}
	if opts.logs != "" {
		if err := os.MkdirAll(opts.logs, 0o755); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 2
		}
	}

	rep := report{Harness: "verana-node/testharness", Command: strings.Join(append([]string{"harness"}, os.Args[1:]...), " "), Started: time.Now().UTC(), Chain: status}
	done := map[int]string{}
	for _, j := range sel {
		var r result
		switch {
		case ctx.Err() != nil:
			r = skipped(j, "the run was interrupted")
		default:
			if why := failedDependency(j.ID, done); why != "" {
				r = skipped(j, why)
				fmt.Printf("⏭  journey %d [%s] %s: skipped, %s\n", j.ID, j.Area, j.Name, why)
			} else {
				r = runOne(ctx, client, j, opts)
			}
		}
		done[j.ID] = r.Status
		rep.Journeys = append(rep.Journeys, r)
		if !opts.dryRun {
			finish(&rep, client, status)
			if err := writeReports(rep, opts); err != nil {
				fmt.Fprintln(os.Stderr, err)
			}
		}
	}
	if !opts.dryRun {
		rctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		if err := lib.RestoreCreationFees(client, rctx); err != nil {
			fmt.Fprintf(os.Stderr, "harness: restore the creation fees: %v\n", err)
		}
		cancel()
		pruneKeys(ctx, client)
	}
	finish(&rep, client, status)
	printSummary(os.Stdout, rep)
	if opts.dryRun {
		return 0
	}
	if err := writeReports(rep, opts); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	if rep.Totals[statusFail] > 0 {
		return 1
	}
	return 0
}

// pruneKeys deletes the keys the run created, unless KEEP_KEYS is set or the run was interrupted.
func pruneKeys(ctx context.Context, client cosmosclient.Client) {
	if lib.PlatformKeepKeys() || ctx.Err() != nil {
		return
	}
	pctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	deleted, kept, returned, err := lib.PlatformPruneKeys(pctx, client)
	if err != nil {
		fmt.Fprintf(os.Stderr, "harness: prune the keys of the run: %v\n", err)
	}
	if deleted+kept == 0 {
		return
	}
	line := fmt.Sprintf("deleted the %d keys the run created", deleted)
	if returned.IsPositive() {
		line += fmt.Sprintf(", after returning %s to the faucet", lib.Uvna(returned))
	}
	if kept > 0 {
		line += fmt.Sprintf("; kept %d still holding coins", kept)
	}
	fmt.Println(line)
}

// failedDependency explains why j cannot run when a journey it depends on ran in this invocation and did not pass.
func failedDependency(id int, done map[int]string) string {
	for _, d := range dependsOn[id] {
		if s, ran := done[d]; ran && s != statusPass && s != statusKnown && s != statusRun {
			return fmt.Sprintf("journey %d, whose saved results it reuses, did not pass", d)
		}
	}
	return ""
}

func skipped(j journeys.Journey, why string) result {
	return result{ID: j.ID, Area: j.Area, Name: j.Name, Needs: j.Needs, Status: statusSkip, Reason: why}
}

func runOne(ctx context.Context, client cosmosclient.Client, j journeys.Journey, opts options) result {
	r := result{ID: j.ID, Area: j.Area, Name: j.Name, Needs: j.Needs}
	if why := lib.PlatformUnmetAll(ctx, client, j.Needs); why != "" {
		if !opts.force {
			r.Status, r.Reason = statusSkip, "needs "+why
			fmt.Printf("⏭  journey %d [%s] %s: skipped, needs %s\n", j.ID, j.Area, j.Name, why)
			return r
		}
		fmt.Printf("journey %d needs %s: running anyway (--force)\n", j.ID, why)
	}
	if opts.dryRun {
		r.Status, r.Reason = statusRun, "would run"
		fmt.Printf("▶  journey %d [%s] %s: would run\n", j.ID, j.Area, j.Name)
		return r
	}
	var log io.Writer
	if opts.logs != "" {
		r.Log = filepath.Join(opts.logs, fmt.Sprintf("journey-%04d.log", j.ID))
		f, err := os.Create(r.Log)
		if err != nil {
			r.Status, r.Reason = statusFail, err.Error()
			return r
		}
		defer f.Close()
		log = f
	}
	banner := fmt.Sprintf("\n════ Journey %d [%s] %s ════\n", j.ID, j.Area, j.Name)
	fmt.Print(banner)
	if log != nil {
		fmt.Fprint(log, banner)
	}
	start := time.Now()
	out, err := attempt(ctx, client, j, opts, log)
	if out == nil {
		r.Status, r.Reason = statusFail, err.Error()
		return r
	}
	if err != nil || len(out.Failed) > 0 {
		// a feeder that moved the genesis rate during the journey changed the amounts it priced: run it once more
		if moved := rateMoved(ctx, client, out.rateBefore); moved != "" && ctx.Err() == nil {
			line := fmt.Sprintf("↻  journey %d: %s during the run, which priced its amounts before; running it again", j.ID, moved)
			fmt.Println(line)
			if log != nil {
				fmt.Fprintln(log, line)
			}
			if again, aerr := attempt(ctx, client, j, opts, log); again != nil {
				out, err = again, aerr
				r.Retried = true
			}
		}
	}
	r.Seconds = time.Since(start).Round(time.Millisecond).Seconds()
	r.Passed, r.Failed, r.Known, r.Fixed = out.Passed, out.Failed, out.Known, out.Fixed
	r.Status, r.Reason = verdict(err, out.Failed, out.Known)
	line := fmt.Sprintf("──── Journey %d: %s in %s", j.ID, r.Status, time.Duration(r.Seconds*float64(time.Second)).Round(time.Second))
	if r.Reason != "" {
		line += ": " + r.Reason
	}
	if len(r.Known) > 0 {
		line += fmt.Sprintf(" (%d known deviation(s))", len(r.Known))
	}
	fmt.Println(line)
	if log != nil {
		fmt.Fprintln(log, line)
	}
	return r
}

// verdict is the status and reason of a journey that returned err after printing the failed expectations and
// the known deviations: a failed expectation fails it even when it returned nil.
func verdict(err error, failed, known []string) (string, string) {
	switch {
	case err != nil:
		return statusFail, err.Error()
	case len(failed) > 0:
		return statusFail, fmt.Sprintf("%d expectation(s) failed: %s", len(failed), strings.Join(failed, "; "))
	case len(known) > 0:
		return statusKnown, ""
	}
	return statusPass, ""
}

// attemptOutput is what one run of a journey printed, and the genesis rate's last update before it.
type attemptOutput struct {
	*lib.PlatformOutput
	rateBefore time.Time
}

// attempt runs j once, capturing its output; a nil output means the capture could not start.
func attempt(ctx context.Context, client cosmosclient.Client, j journeys.Journey, opts options, log io.Writer) (*attemptOutput, error) {
	before, _ := lib.PlatformGenesisRateUpdated(ctx, client)
	out, err := lib.PlatformCapture(log)
	if err != nil {
		return nil, err
	}
	err = guarded(ctx, client, j, opts.timeout)
	out.Stop()
	return &attemptOutput{PlatformOutput: out, rateBefore: before}, err
}

// rateMoved describes a change of the genesis rate since before, or returns "".
func rateMoved(ctx context.Context, client cosmosclient.Client, before time.Time) string {
	if before.IsZero() {
		return ""
	}
	after, err := lib.PlatformGenesisRateUpdated(ctx, client)
	if err != nil || after.Equal(before) {
		return ""
	}
	return fmt.Sprintf("the genesis exchange rate was updated (%s, then %s)", before.UTC().Format(time.RFC3339), after.UTC().Format(time.RFC3339))
}

// guarded runs j, turning a panic into an error. After timeout it cancels the journey's context and waits for
// the journey to return, so that it never overlaps the next one.
func guarded(ctx context.Context, client cosmosclient.Client, j journeys.Journey, timeout time.Duration) error {
	jctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		defer func() {
			if p := recover(); p != nil {
				done <- fmt.Errorf("panic: %v", p)
			}
		}()
		done <- j.Run(jctx, client)
	}()
	select {
	case err := <-done:
		return err
	case <-jctx.Done():
	}
	cancel()
	for {
		select {
		case err := <-done:
			switch {
			case ctx.Err() != nil:
				return errors.New("interrupted")
			case err != nil:
				return fmt.Errorf("timed out after %s: %w", timeout, err)
			default:
				return fmt.Errorf("timed out after %s", timeout)
			}
		case <-time.After(time.Minute):
			fmt.Printf("journey %d: waiting for it to stop after its context was cancelled\n", j.ID)
		}
	}
}

func printHeader(s lib.PlatformStatus) {
	cfg := lib.PlatformConfig()
	fmt.Printf("Verana test harness: network %s, chain %s\n", s.Network, s.ChainID)
	fmt.Printf("  node     %s (REST %s)\n", s.NodeRPC, s.NodeREST)
	fmt.Printf("  keyring  %s (%s)\n", s.HomeDir, cfg.KeyringBackend)
	fmt.Printf("  faucet   %s %s holding %s\n", s.Faucet, s.FaucetAddress, s.FaucetBalance)
	fmt.Printf("  council  %s\n", s.Council)
	fmt.Printf("  epoch    epoch_length %s; short-epoch journeys run when it is at most %s\n", s.EpochLength, s.ShortEpochMax)
}

// finish totals the results and measures what the faucet spent.
func finish(rep *report, client cosmosclient.Client, s lib.PlatformStatus) {
	rep.Finished = time.Now().UTC()
	rep.Seconds = rep.Finished.Sub(rep.Started).Round(time.Second).Seconds()
	rep.Totals = map[string]int{statusPass: 0, statusKnown: 0, statusSkip: 0, statusFail: 0}
	for _, r := range rep.Journeys {
		rep.Totals[r.Status]++
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if b, err := lib.BalanceOf(client, ctx, s.FaucetAddress, "uvna"); err == nil && !s.FaucetUvna.IsNil() {
		if s.FaucetUvna.GTE(b) {
			rep.FaucetSpent = lib.Uvna(s.FaucetUvna.Sub(b)).String()
		} else {
			rep.FaucetSpent = "-" + lib.Uvna(b.Sub(s.FaucetUvna)).String()
		}
	}
}

func printSummary(w io.Writer, rep report) {
	fmt.Fprintln(w, "\n════════════════════════════════ Summary ════════════════════════════════")
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tAREA\tSTATUS\tTIME\tJOURNEY\tDETAIL")
	for _, r := range rep.Journeys {
		t := "-"
		if r.Seconds > 0 {
			t = time.Duration(r.Seconds * float64(time.Second)).Round(time.Second).String()
		}
		fmt.Fprintf(tw, "%d\t%s\t%s\t%s\t%s\t%s\n", r.ID, r.Area, r.Status, t, r.Name, detail(r))
	}
	tw.Flush()
	fmt.Fprintf(w, "\nPASS %d  KNOWN %d  SKIP %d  FAIL %d  (%d journeys in %s",
		rep.Totals[statusPass], rep.Totals[statusKnown], rep.Totals[statusSkip], rep.Totals[statusFail], len(rep.Journeys),
		time.Duration(rep.Seconds*float64(time.Second)))
	if rep.FaucetSpent != "" {
		fmt.Fprintf(w, ", faucet spent %s", rep.FaucetSpent)
	}
	fmt.Fprintln(w, ")")
}

func detail(r result) string {
	var parts []string
	if r.Reason != "" {
		parts = append(parts, oneLine(r.Reason, 160))
	}
	if len(r.Known) > 0 {
		parts = append(parts, fmt.Sprintf("known: %s", strings.Join(r.Known, "; ")))
	}
	if len(r.Fixed) > 0 {
		parts = append(parts, fmt.Sprintf("no longer reproduces: %s", strings.Join(r.Fixed, "; ")))
	}
	if r.Retried {
		parts = append(parts, "run twice: the genesis exchange rate moved during the first run")
	}
	return strings.Join(parts, " | ")
}

func writeReports(rep report, opts options) error {
	if opts.json != "" {
		// logs are named relative to the report
		rep.Journeys = slices.Clone(rep.Journeys)
		for i, r := range rep.Journeys {
			if rel, err := filepath.Rel(filepath.Dir(opts.json), r.Log); err == nil && r.Log != "" {
				rep.Journeys[i].Log = rel
			}
		}
		bz, err := json.MarshalIndent(rep, "", "  ")
		if err != nil {
			return err
		}
		if err := writeFile(opts.json, append(bz, '\n')); err != nil {
			return err
		}
	}
	if opts.markdown != "" {
		var b strings.Builder
		fmt.Fprintf(&b, "### Verana test harness on %s (%s)\n\n", rep.Chain.ChainID, rep.Chain.Network)
		fmt.Fprintf(&b, "PASS %d · KNOWN %d · SKIP %d · FAIL %d\n\n", rep.Totals[statusPass], rep.Totals[statusKnown], rep.Totals[statusSkip], rep.Totals[statusFail])
		b.WriteString("| ID | Area | Journey | Status | Time | Detail |\n|---:|---|---|---|---:|---|\n")
		for _, r := range rep.Journeys {
			fmt.Fprintf(&b, "| %d | %s | %s | %s | %.0fs | %s |\n", r.ID, r.Area, r.Name, r.Status, r.Seconds, strings.ReplaceAll(detail(r), "|", "/"))
		}
		if err := writeFile(opts.markdown, []byte(b.String())); err != nil {
			return err
		}
	}
	return nil
}

// writeFile replaces path atomically.
func writeFile(path string, data []byte) error {
	if dir := filepath.Dir(path); dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func oneLine(s string, max int) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > max {
		s = s[:max] + "…"
	}
	return s
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func joinIDs(ids []int) string {
	s := make([]string, len(ids))
	for i, id := range ids {
		s[i] = strconv.Itoa(id)
	}
	return strings.Join(s, ",")
}
