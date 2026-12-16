package main

import (
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
)

const base = "test/conformance/"

type sample struct {
	group, id string
	// Each input is encoded independently. Decode all wires into the same object.
	inputs    [][]string
	wires     []string
	expected  []string
	canonical string
}

func readJSON(name string, dst any) error {
	b, err := os.ReadFile(base + name)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, dst)
}

func optionalArgs(fields map[string]string, expected bool) []string {
	args := []string{"OptionalDefaults", "-", "-", "-"}
	if expected {
		args = []string{"OptionalDefaults", "5", "0", "61"}
	}
	for i, k := range []string{"priority", "count", "label"} {
		if v, ok := fields[k]; ok {
			if k == "label" {
				v = hex.EncodeToString([]byte(v))
			}
			args[i+1] = v
		}
	}
	return args
}

func loadSamples() ([]sample, error) {
	var seeds struct {
		Vectors []struct {
			Case, ID, Type, Hex, Bits string
			Tag                       int
			Value                     any
			Bytes                     string `json:"bytes_hex"`
		}
	}
	if err := readJSON("seed-vectors.json", &seeds); err != nil {
		return nil, err
	}
	types := map[string]string{"int:0": "I32", "int:14": "Tag14", "int:15": "Tag15", "int:255": "Tag255", "unsigned byte:0": "U8", "unsigned short:0": "U16", "unsigned int:0": "U32", "long:0": "I64", "bool:1": "Boolean", "float:0": "F32", "double:0": "F64", "string:0": "Text", "string:1": "Text1", "vector<byte>:0": "Binary"}
	var all []sample
	for _, v := range seeds.Vectors {
		name := types[v.Type+":"+strconv.Itoa(v.Tag)]
		if name == "" {
			return nil, fmt.Errorf("no binding for %s", v.ID)
		}
		value := fmt.Sprint(v.Value)
		switch v.Type {
		case "string":
			value = hex.EncodeToString([]byte(value))
		case "float", "double":
			value = v.Bits
		case "vector<byte>":
			value = v.Bytes
		}
		a := []string{name, value}
		all = append(all, sample{v.Case, v.ID, [][]string{a}, []string{v.Hex}, a, v.Hex})
	}
	var opt struct {
		Case    string
		Vectors []struct {
			ID, Hex string
			Set     map[string]string
		}
		Legacy struct {
			Input  string `json:"input_hex"`
			Output string `json:"reencode_hex"`
		}
		Reuse struct {
			Order    []string `json:"decode_in_order"`
			Expected map[string]string
		}
	}
	if err := readJSON("optional-vectors.json", &opt); err != nil {
		return nil, err
	}
	byID := map[string]sample{}
	for _, v := range opt.Vectors {
		s := sample{opt.Case, v.ID, [][]string{optionalArgs(v.Set, false)}, []string{v.Hex}, optionalArgs(v.Set, true), v.Hex}
		all = append(all, s)
		byID[v.ID] = s
	}
	// Legacy input is decode-only. It must never become a producer baseline.
	legacy := sample{opt.Case, "legacy", nil, []string{opt.Legacy.Input}, optionalArgs(nil, true), opt.Legacy.Output}
	reuse := sample{group: "BIN-18", id: "reuse", expected: optionalArgs(opt.Reuse.Expected, true)}
	if len(opt.Reuse.Order) < 2 {
		return nil, fmt.Errorf("missing reuse sequence")
	}
	for _, id := range opt.Reuse.Order {
		s, ok := byID[id]
		if !ok {
			return nil, fmt.Errorf("unknown reuse input %q", id)
		}
		reuse.inputs = append(reuse.inputs, s.inputs[0])
		reuse.wires = append(reuse.wires, s.canonical)
		reuse.canonical = s.canonical
	}
	return append(all, legacy, reuse), nil
}

func selectSamples(group, priority string) ([]sample, error) {
	f, err := os.Open(base + "cases.csv")
	if err != nil {
		return nil, err
	}
	defer f.Close()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		return nil, err
	}
	priorities := map[string]string{}
	for _, row := range rows {
		if len(row) != 7 {
			return nil, fmt.Errorf("invalid case row %v", row)
		}
		priorities[row[0]] = row[1]
	}
	all, err := loadSamples()
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var selected []sample
	for _, s := range all {
		if seen[s.id] || s.id == "" || priorities[s.group] == "" {
			return nil, fmt.Errorf("invalid sample %s/%s", s.group, s.id)
		}
		seen[s.id] = true
		for _, wire := range append([]string{s.canonical}, s.wires...) {
			if _, err := hex.DecodeString(wire); err != nil || wire == "" {
				return nil, fmt.Errorf("%s: invalid wire %q", s.id, wire)
			}
		}
		if (group == "" || group == s.group) && (priority == "" || priority == priorities[s.group]) {
			selected = append(selected, s)
		}
	}
	if len(selected) == 0 {
		return nil, fmt.Errorf("no implemented samples for case=%q priority=%q", group, priority)
	}
	return selected, nil
}
