package lib

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/cosmos/cosmos-sdk/crypto/keys/secp256k1"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/grpc"
	gogoproto "github.com/cosmos/gogoproto/proto"
	"github.com/ignite/cli/v28/ignite/pkg/cosmosclient"
	"google.golang.org/grpc/metadata"
)

// QryRESTBase is the REST endpoint: NODE_REST, else the host of NODE_RPC on port 1317.
func QryRESTBase() string {
	if v := os.Getenv("NODE_REST"); v != "" {
		return strings.TrimRight(v, "/")
	}
	u, err := url.Parse(os.Getenv("NODE_RPC"))
	if err != nil || u.Hostname() == "" {
		return "http://localhost:1317"
	}
	return u.Scheme + "://" + u.Hostname() + ":1317"
}

// QryResponse is the answer of a REST query.
type QryResponse struct {
	Path        string
	Status      int
	ContentType string
	Height      int64
	Body        []byte
	JSON        any
}

var qryHTTP = &http.Client{Timeout: 30 * time.Second}

// QryGet sends GET path?query to the REST endpoint; JSON bodies are decoded with json.Number.
func QryGet(ctx context.Context, path string, query url.Values, header ...string) (*QryResponse, error) {
	target := QryRESTBase() + path
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	resp, err := qryHTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	r := &QryResponse{Path: path + "?" + query.Encode(), Status: resp.StatusCode, ContentType: resp.Header.Get("Content-Type"), Body: body}
	r.Height, _ = strconv.ParseInt(resp.Header.Get("X-Cosmos-Block-Height"), 10, 64)
	r.JSON, _ = QryDecode(body)
	return r, nil
}

// QryDecode decodes JSON with json.Number; nil when b is not JSON.
func QryDecode(b []byte) (any, error) {
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	var v any
	if err := d.Decode(&v); err != nil {
		return nil, err
	}
	if d.More() {
		return nil, fmt.Errorf("trailing data")
	}
	return v, nil
}

// QryParams builds query parameters from key/value pairs.
func QryParams(kv ...string) url.Values {
	v := url.Values{}
	for i := 0; i+1 < len(kv); i += 2 {
		v.Add(kv[i], kv[i+1])
	}
	return v
}

// OK reports a 200 answer with a JSON body.
func (r *QryResponse) OK() bool {
	return r != nil && r.Status == http.StatusOK && strings.HasPrefix(r.ContentType, "application/json") && r.JSON != nil
}

// Refused reports an error answer with HTTP status httpStatus and gRPC code grpcCode in a JSON body.
func (r *QryResponse) Refused(httpStatus, grpcCode int) bool {
	return r != nil && r.Status == httpStatus && r.Code() == grpcCode
}

// Code is the gRPC code of a JSON error answer, -1 when there is none.
func (r *QryResponse) Code() int {
	if r == nil {
		return -1
	}
	n, ok := QryAt(r.JSON, "code").(json.Number)
	if !ok {
		return -1
	}
	v, err := n.Int64()
	if err != nil {
		return -1
	}
	return int(v)
}

// Message is the message of a JSON error answer.
func (r *QryResponse) Message() string {
	if r == nil {
		return ""
	}
	s, _ := QryAt(r.JSON, "message").(string)
	return s
}

// At returns the value at a dotted path of the body.
func (r *QryResponse) At(path string) any {
	if r == nil {
		return nil
	}
	return QryAt(r.JSON, path)
}

// Str returns the string at path, "" when absent or not a string.
func (r *QryResponse) Str(path string) string {
	s, _ := r.At(path).(string)
	return s
}

// U64 returns the 64-bit integer at path, encoded as a string or a number; 0 when absent.
func (r *QryResponse) U64(path string) uint64 {
	return QryU64(r.At(path))
}

// Len returns the length of the array at path, -1 when it is not an array.
func (r *QryResponse) Len(path string) int {
	a, ok := r.At(path).([]any)
	if !ok {
		return -1
	}
	return len(a)
}

// List returns the array at path.
func (r *QryResponse) List(path string) []any {
	a, _ := r.At(path).([]any)
	return a
}

func (r *QryResponse) String() string {
	if r == nil {
		return "<no answer>"
	}
	b := string(r.Body)
	if len(b) > 600 {
		b = b[:600] + "..."
	}
	return fmt.Sprintf("GET %s -> %d %s %s", r.Path, r.Status, r.ContentType, b)
}

// QryAt returns the value at a dotted path, array indexes included ("versions.0.id").
func QryAt(v any, path string) any {
	if path == "" {
		return v
	}
	for _, p := range strings.Split(path, ".") {
		switch t := v.(type) {
		case map[string]any:
			v = t[p]
		case []any:
			i, err := strconv.Atoi(p)
			if err != nil || i < 0 || i >= len(t) {
				return nil
			}
			v = t[i]
		default:
			return nil
		}
	}
	return v
}

// QryU64 reads a JSON integer, string or number; 0 when it is neither.
func QryU64(v any) uint64 {
	switch t := v.(type) {
	case string:
		n, _ := strconv.ParseUint(t, 10, 64)
		return n
	case json.Number:
		n, _ := strconv.ParseUint(t.String(), 10, 64)
		return n
	}
	return 0
}

// QryU64s reads an array of JSON integers.
func QryU64s(v any) []uint64 {
	a, _ := v.([]any)
	out := make([]uint64, 0, len(a))
	for _, x := range a {
		out = append(out, QryU64(x))
	}
	return out
}

// QryTime parses a JSON timestamp; zero when absent.
func QryTime(v any) time.Time {
	s, _ := v.(string)
	t, _ := time.Parse(time.RFC3339Nano, s)
	return t
}

var (
	qryDigits   = regexp.MustCompile(`^(0|[1-9][0-9]*)$`)
	qryDecimal  = regexp.MustCompile(`^-?(0|[1-9][0-9]*)\.[0-9]{18}$`)
	qryDuration = regexp.MustCompile(`^-?[0-9]+(\.[0-9]+)?s$`)
	qrySnake    = regexp.MustCompile(`^[a-z][a-z0-9]*(_[a-z0-9]+)*$`)
	qryEnum     = regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`)
)

// QryKind checks one encoding of the JSON API:
// u64 (64-bit integer as a decimal string), u32 (JSON number), str, bool, time (RFC 3339),
// dec (decimal string, 18 places), dur (duration "Ns"), addr (verana account), enum (enum name),
// coins (array of denom/amount), u64s (array of u64), any; a trailing "?" also accepts null.
func QryKind(v any, kind string) bool {
	if strings.HasSuffix(kind, "?") {
		if v == nil {
			return true
		}
		kind = strings.TrimSuffix(kind, "?")
	}
	switch kind {
	case "any":
		return v != nil
	case "u64":
		s, ok := v.(string)
		if !ok || !qryDigits.MatchString(s) {
			return false
		}
		_, err := strconv.ParseUint(s, 10, 64)
		return err == nil
	case "u32":
		n, ok := v.(json.Number)
		if !ok {
			return false
		}
		x, err := strconv.ParseUint(n.String(), 10, 32)
		return err == nil && x <= 1<<32-1
	case "str":
		_, ok := v.(string)
		return ok
	case "bool":
		_, ok := v.(bool)
		return ok
	case "time":
		s, ok := v.(string)
		if !ok {
			return false
		}
		_, err := time.Parse(time.RFC3339Nano, s)
		return err == nil
	case "dec":
		s, ok := v.(string)
		return ok && qryDecimal.MatchString(s)
	case "dur":
		s, ok := v.(string)
		return ok && qryDuration.MatchString(s)
	case "addr":
		s, ok := v.(string)
		if !ok {
			return false
		}
		_, err := sdk.GetFromBech32(s, addressPrefix)
		return err == nil
	case "enum":
		s, ok := v.(string)
		return ok && qryEnum.MatchString(s)
	case "coins":
		a, ok := v.([]any)
		if !ok {
			return false
		}
		for _, c := range a {
			if !QryKind(QryAt(c, "denom"), "str") || !QryKind(QryAt(c, "amount"), "u64") {
				return false
			}
		}
		return true
	case "u64s":
		a, ok := v.([]any)
		if !ok {
			return false
		}
		for _, x := range a {
			if !QryKind(x, "u64") {
				return false
			}
		}
		return true
	}
	return false
}

// QryKinds checks the encoding of each field of obj (dotted paths, see QryKind) and lists the failures.
func QryKinds(obj any, kinds map[string]string) []string {
	var bad []string
	for path, kind := range kinds {
		if v := QryAt(obj, path); !QryKind(v, kind) {
			bad = append(bad, fmt.Sprintf("%s=%v is not %s", path, v, kind))
		}
	}
	sort.Strings(bad)
	return bad
}

// QryKeys returns the sorted keys of a JSON object.
func QryKeys(v any) []string {
	m, _ := v.(map[string]any)
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// QryNonSnake lists the object keys of v, at any depth, that are not snake_case.
func QryNonSnake(v any) []string {
	var bad []string
	var walk func(any)
	walk = func(v any) {
		switch t := v.(type) {
		case map[string]any:
			for k, x := range t {
				if !qrySnake.MatchString(k) {
					bad = append(bad, k)
				}
				walk(x)
			}
		case []any:
			for _, x := range t {
				walk(x)
			}
		}
	}
	walk(v)
	sort.Strings(bad)
	return bad
}

// QryAtHeight returns ctx carrying the block height of a gRPC query.
func QryAtHeight(ctx context.Context, height int64) context.Context {
	if height <= 0 {
		return ctx
	}
	return metadata.AppendToOutgoingContext(ctx, grpc.GRPCBlockHeightHeader, strconv.FormatInt(height, 10))
}

// QrySameAsGRPC compares the REST answer r with the answer of call, run at r's height, in the codec's JSON.
func QrySameAsGRPC(client cosmosclient.Client, ctx context.Context, r *QryResponse, call func(context.Context) (gogoproto.Message, error)) error {
	if r == nil || !r.OK() {
		return fmt.Errorf("no REST answer to compare: %s", r)
	}
	msg, err := call(QryAtHeight(ctx, r.Height))
	if err != nil {
		return fmt.Errorf("gRPC query at height %d: %w", r.Height, err)
	}
	bz, err := client.Context().Codec.MarshalJSON(msg)
	if err != nil {
		return err
	}
	g, err := QryDecode(bz)
	if err != nil {
		return err
	}
	if d := QryDiff(r.JSON, g, ""); d != "" {
		return fmt.Errorf("REST and gRPC differ at height %d: %s", r.Height, d)
	}
	return nil
}

// QryDiff returns the first path where a and b differ, "" when they are equal.
func QryDiff(a, b any, path string) string {
	switch ta := a.(type) {
	case map[string]any:
		tb, ok := b.(map[string]any)
		if !ok {
			return fmt.Sprintf("%s: %v vs %v", path, a, b)
		}
		keys := map[string]bool{}
		for k := range ta {
			keys[k] = true
		}
		for k := range tb {
			keys[k] = true
		}
		sorted := make([]string, 0, len(keys))
		for k := range keys {
			sorted = append(sorted, k)
		}
		sort.Strings(sorted)
		for _, k := range sorted {
			if d := QryDiff(ta[k], tb[k], path+"."+k); d != "" {
				return d
			}
		}
		return ""
	case []any:
		tb, ok := b.([]any)
		if !ok || len(ta) != len(tb) {
			return fmt.Sprintf("%s: %v vs %v", path, a, b)
		}
		for i := range ta {
			if d := QryDiff(ta[i], tb[i], fmt.Sprintf("%s.%d", path, i)); d != "" {
				return d
			}
		}
		return ""
	}
	if !reflect.DeepEqual(a, b) {
		return fmt.Sprintf("%s: %v vs %v", path, a, b)
	}
	return ""
}

// QryJCS serializes v with sorted keys and no insignificant whitespace (RFC 8785 for the integer and string values of a schema).
func QryJCS(v any) (string, error) {
	var b strings.Builder
	var write func(any) error
	write = func(v any) error {
		switch t := v.(type) {
		case map[string]any:
			keys := QryKeys(t)
			sort.Slice(keys, func(i, j int) bool { return qryUTF16Less(keys[i], keys[j]) })
			b.WriteByte('{')
			for i, k := range keys {
				if i > 0 {
					b.WriteByte(',')
				}
				if err := write(k); err != nil {
					return err
				}
				b.WriteByte(':')
				if err := write(t[k]); err != nil {
					return err
				}
			}
			b.WriteByte('}')
		case []any:
			b.WriteByte('[')
			for i, x := range t {
				if i > 0 {
					b.WriteByte(',')
				}
				if err := write(x); err != nil {
					return err
				}
			}
			b.WriteByte(']')
		case string:
			var buf bytes.Buffer
			enc := json.NewEncoder(&buf)
			enc.SetEscapeHTML(false)
			if err := enc.Encode(t); err != nil {
				return err
			}
			b.WriteString(strings.TrimSuffix(buf.String(), "\n"))
		case json.Number:
			f, err := t.Float64()
			if err != nil {
				return err
			}
			b.WriteString(strconv.FormatFloat(f, 'f', -1, 64))
		case bool:
			b.WriteString(strconv.FormatBool(t))
		case nil:
			b.WriteString("null")
		default:
			return fmt.Errorf("unexpected JSON value %T", v)
		}
		return nil
	}
	err := write(v)
	return b.String(), err
}

// qryUTF16Less orders keys by UTF-16 code units, as RFC 8785 does.
func qryUTF16Less(a, b string) bool {
	ra, rb := []rune(a), []rune(b)
	for i := 0; i < len(ra) && i < len(rb); i++ {
		if ra[i] != rb[i] {
			return ra[i] < rb[i]
		}
	}
	return len(ra) < len(rb)
}

// QryRandomAddress returns a new account address that nobody holds.
func QryRandomAddress() string {
	return sdk.MustBech32ifyAddressBytes(addressPrefix, secp256k1.GenPrivKey().PubKey().Address())
}

// QryMaxU64 is the largest uint64, an id no entry holds.
const QryMaxU64 = "18446744073709551615"
