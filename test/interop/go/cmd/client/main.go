package main

import (
	"fmt"

	"math"
	"net"
	"os"
	"strings"
	"time"

	"github.com/TarsCloud/TarsGo/tars"

	"tars-interop-go/gen/interopcommon"
	"tars-interop-go/gen/interoptest"
)

func makeLeafA() interoptest.LeafDetail {
	return interoptest.LeafDetail{
		Flag:          true,
		BVal:          -42,
		UbVal:         250,
		SVal:          -12345,
		UsVal:         60000,
		IVal:          -987654321,
		UiVal:         3000000000,
		LVal:          -9000000000123,
		FVal:          3.25,
		DVal:          -123456.625,
		StrVal:        "hello-tars-跨语言-🚀",
		BinaryPayload: []int8{0x00, 0x01, 0x7f, -128, -2, -1},
		OptBool:       false,
		OptNegInt:     777,
		OptFloat:      -1.5,
		OptStr:        "custom-leaf-a",
		OptStatus:     interoptest.StatusCode_STATUS_DEGRADED,
	}
}

func makeLeafB() interoptest.LeafDetail {
	return interoptest.LeafDetail{
		Flag:          false,
		BVal:          127,
		UbVal:         0,
		SVal:          32767,
		UsVal:         1024,
		IVal:          42,
		UiVal:         4294967290,
		LVal:          9000000000999,
		FVal:          -0.5,
		DVal:          98765.125,
		StrVal:        "leaf-b-中文",
		BinaryPayload: []int8{-86, 85, 0},
		OptBool:       true,
		OptNegInt:     -42,
		OptFloat:      2.5,
		OptStr:        "default-leaf",
		OptStatus:     interoptest.StatusCode_STATUS_PENDING,
	}
}

func makeMetaA() interopcommon.CommonMeta {
	return interopcommon.CommonMeta{
		TraceId:     "trace-001",
		SourceLang:  "client",
		TimestampMs: 1700000001000,
		Status:      interopcommon.CommonStatus_COMMON_OK,
		Priority:    10,
		Headers: map[string]string{
			"x-env":   "interop",
			"x-empty": "",
		},
	}
}

func makeMetaB() interopcommon.CommonMeta {
	return interopcommon.CommonMeta{
		TraceId:     "trace-002",
		SourceLang:  "worker",
		TimestampMs: 1700000002500,
		Status:      interopcommon.CommonStatus_COMMON_CREATED,
		Priority:    20,
		Headers: map[string]string{
			"x-role": "batch",
		},
	}
}

func makeProbeBase() interoptest.LeafDetail {
	var p interoptest.LeafDetail
	p.ResetDefault()
	p.Flag = false
	p.BVal = 1
	p.UbVal = 2
	p.SVal = 3
	p.UsVal = 4
	p.IVal = 303
	p.UiVal = 5
	p.LVal = 6
	p.FVal = 0.5
	p.DVal = 1.25
	p.StrVal = "req-only"
	return p
}

func assertEq[T comparable](ctx string, got, want T) error {
	if got != want {
		return fmt.Errorf("%s: got=%v, want=%v", ctx, got, want)
	}
	return nil
}

func assertFloat32Eq(ctx string, got, want float32) error {
	if math.Abs(float64(got-want)) > 1e-6 {
		return fmt.Errorf("%s: got=%v, want=%v", ctx, got, want)
	}
	return nil
}

func assertFloat64Eq(ctx string, got, want float64) error {
	if math.Abs(got-want) > 1e-9 {
		return fmt.Errorf("%s: got=%v, want=%v", ctx, got, want)
	}
	return nil
}

func assertInt8SliceEq(ctx string, got, want []int8) error {
	if len(got) != len(want) {
		return fmt.Errorf("%s: len got=%d (%v), want=%d (%v)", ctx, len(got), got, len(want), want)
	}
	for i := range want {
		if got[i] != want[i] {
			return fmt.Errorf("%s[%d]: got=%d, want=%d", ctx, i, got[i], want[i])
		}
	}
	return nil
}

func assertInt32SliceEq(ctx string, got, want []int32) error {
	if len(got) != len(want) {
		return fmt.Errorf("%s: len got=%d (%v), want=%d (%v)", ctx, len(got), got, len(want), want)
	}
	for i := range want {
		if got[i] != want[i] {
			return fmt.Errorf("%s[%d]: got=%d, want=%d", ctx, i, got[i], want[i])
		}
	}
	return nil
}

func assertStringSliceEq(ctx string, got, want []string) error {
	if len(got) != len(want) {
		return fmt.Errorf("%s: len got=%d (%q), want=%d (%q)", ctx, len(got), got, len(want), want)
	}
	for i := range want {
		if got[i] != want[i] {
			return fmt.Errorf("%s[%d]: got=%q, want=%q", ctx, i, got[i], want[i])
		}
	}
	return nil
}

func assertStringMapEq(ctx string, got, want map[string]string) error {
	if len(got) != len(want) {
		return fmt.Errorf("%s: len got=%d (%v), want=%d (%v)", ctx, len(got), got, len(want), want)
	}
	for k, wv := range want {
		gv, ok := got[k]
		if !ok {
			return fmt.Errorf("%s: missing key %q", ctx, k)
		}
		if gv != wv {
			return fmt.Errorf("%s[%q]: got=%q, want=%q", ctx, k, gv, wv)
		}
	}
	return nil
}

func assertStringInt32MapEq(ctx string, got, want map[string]int32) error {
	if len(got) != len(want) {
		return fmt.Errorf("%s: len got=%d (%v), want=%d (%v)", ctx, len(got), got, len(want), want)
	}
	for k, wv := range want {
		gv, ok := got[k]
		if !ok {
			return fmt.Errorf("%s: missing key %q", ctx, k)
		}
		if gv != wv {
			return fmt.Errorf("%s[%q]: got=%d, want=%d", ctx, k, gv, wv)
		}
	}
	return nil
}

func assertGroupedMapEq(ctx string, got, want map[int32][]string) error {
	if len(got) != len(want) {
		return fmt.Errorf("%s: len got=%d (%v), want=%d (%v)", ctx, len(got), got, len(want), want)
	}
	for k, wv := range want {
		gv, ok := got[k]
		if !ok {
			return fmt.Errorf("%s: missing key %d", ctx, k)
		}
		if err := assertStringSliceEq(fmt.Sprintf("%s[%d]", ctx, k), gv, wv); err != nil {
			return err
		}
	}
	return nil
}

func assertCommonMetaEq(ctx string, got, want *interopcommon.CommonMeta) error {
	if err := assertEq(ctx+".TraceId", got.TraceId, want.TraceId); err != nil {
		return err
	}
	if err := assertEq(ctx+".SourceLang", got.SourceLang, want.SourceLang); err != nil {
		return err
	}
	if err := assertEq(ctx+".TimestampMs", got.TimestampMs, want.TimestampMs); err != nil {
		return err
	}
	if err := assertEq(ctx+".Status", got.Status, want.Status); err != nil {
		return err
	}
	if err := assertEq(ctx+".Priority", got.Priority, want.Priority); err != nil {
		return err
	}
	return assertStringMapEq(ctx+".Headers", got.Headers, want.Headers)
}

func assertLeafEq(ctx string, got, want *interoptest.LeafDetail) error {
	if err := assertEq(ctx+".Flag", got.Flag, want.Flag); err != nil {
		return err
	}
	if err := assertEq(ctx+".BVal", got.BVal, want.BVal); err != nil {
		return err
	}
	if err := assertEq(ctx+".UbVal", got.UbVal, want.UbVal); err != nil {
		return err
	}
	if err := assertEq(ctx+".SVal", got.SVal, want.SVal); err != nil {
		return err
	}
	if err := assertEq(ctx+".UsVal", got.UsVal, want.UsVal); err != nil {
		return err
	}
	if err := assertEq(ctx+".IVal", got.IVal, want.IVal); err != nil {
		return err
	}
	if err := assertEq(ctx+".UiVal", got.UiVal, want.UiVal); err != nil {
		return err
	}
	if err := assertEq(ctx+".LVal", got.LVal, want.LVal); err != nil {
		return err
	}
	if err := assertFloat32Eq(ctx+".FVal", got.FVal, want.FVal); err != nil {
		return err
	}
	if err := assertFloat64Eq(ctx+".DVal", got.DVal, want.DVal); err != nil {
		return err
	}
	if err := assertEq(ctx+".StrVal", got.StrVal, want.StrVal); err != nil {
		return err
	}
	if err := assertInt8SliceEq(ctx+".BinaryPayload", got.BinaryPayload, want.BinaryPayload); err != nil {
		return err
	}
	if err := assertEq(ctx+".OptBool", got.OptBool, want.OptBool); err != nil {
		return err
	}
	if err := assertEq(ctx+".OptNegInt", got.OptNegInt, want.OptNegInt); err != nil {
		return err
	}
	if err := assertFloat32Eq(ctx+".OptFloat", got.OptFloat, want.OptFloat); err != nil {
		return err
	}
	if err := assertEq(ctx+".OptStr", got.OptStr, want.OptStr); err != nil {
		return err
	}
	return assertEq(ctx+".OptStatus", got.OptStatus, want.OptStatus)
}

func assertMiddleEq(ctx string, got, want *interoptest.MiddleRecord) error {
	if err := assertEq(ctx+".RecordId", got.RecordId, want.RecordId); err != nil {
		return err
	}
	if err := assertEq(ctx+".Category", got.Category, want.Category); err != nil {
		return err
	}
	if err := assertEq(ctx+".Status", got.Status, want.Status); err != nil {
		return err
	}
	if err := assertCommonMetaEq(ctx+".CommonMeta", &got.CommonMeta, &want.CommonMeta); err != nil {
		return err
	}
	if err := assertLeafEq(ctx+".PrimaryLeaf", &got.PrimaryLeaf, &want.PrimaryLeaf); err != nil {
		return err
	}
	if len(got.ExtraLeaves) != len(want.ExtraLeaves) {
		return fmt.Errorf("%s.ExtraLeaves: len got=%d, want=%d", ctx, len(got.ExtraLeaves), len(want.ExtraLeaves))
	}
	for i := range want.ExtraLeaves {
		if err := assertLeafEq(fmt.Sprintf("%s.ExtraLeaves[%d]", ctx, i), &got.ExtraLeaves[i], &want.ExtraLeaves[i]); err != nil {
			return err
		}
	}
	if len(got.NamedLeaves) != len(want.NamedLeaves) {
		return fmt.Errorf("%s.NamedLeaves: len got=%d, want=%d", ctx, len(got.NamedLeaves), len(want.NamedLeaves))
	}
	for k, wv := range want.NamedLeaves {
		gv, ok := got.NamedLeaves[k]
		if !ok {
			return fmt.Errorf("%s.NamedLeaves: missing key %q", ctx, k)
		}
		wvCopy := wv
		if err := assertLeafEq(fmt.Sprintf("%s.NamedLeaves[%q]", ctx, k), &gv, &wvCopy); err != nil {
			return err
		}
	}
	return assertGroupedMapEq(ctx+".GroupedLabels", got.GroupedLabels, want.GroupedLabels)
}

func assertRootEq(ctx string, got, want *interoptest.RootEnvelope) error {
	if err := assertEq(ctx+".EnvelopeId", got.EnvelopeId, want.EnvelopeId); err != nil {
		return err
	}
	if err := assertEq(ctx+".SchemaVersion", got.SchemaVersion, want.SchemaVersion); err != nil {
		return err
	}
	if err := assertMiddleEq(ctx+".PrimaryRecord", &got.PrimaryRecord, &want.PrimaryRecord); err != nil {
		return err
	}
	if len(got.HistoryRecords) != len(want.HistoryRecords) {
		return fmt.Errorf("%s.HistoryRecords: len got=%d, want=%d", ctx, len(got.HistoryRecords), len(want.HistoryRecords))
	}
	for i := range want.HistoryRecords {
		if err := assertMiddleEq(fmt.Sprintf("%s.HistoryRecords[%d]", ctx, i), &got.HistoryRecords[i], &want.HistoryRecords[i]); err != nil {
			return err
		}
	}
	if len(got.RecordIndex) != len(want.RecordIndex) {
		return fmt.Errorf("%s.RecordIndex: len got=%d, want=%d", ctx, len(got.RecordIndex), len(want.RecordIndex))
	}
	for k, wv := range want.RecordIndex {
		gv, ok := got.RecordIndex[k]
		if !ok {
			return fmt.Errorf("%s.RecordIndex: missing key %q", ctx, k)
		}
		wvCopy := wv
		if err := assertMiddleEq(fmt.Sprintf("%s.RecordIndex[%q]", ctx, k), &gv, &wvCopy); err != nil {
			return err
		}
	}
	if err := assertCommonMetaEq(ctx+".EnvelopeMeta", &got.EnvelopeMeta, &want.EnvelopeMeta); err != nil {
		return err
	}
	if err := assertStringSliceEq(ctx+".Tags", got.Tags, want.Tags); err != nil {
		return err
	}
	return assertEq(ctx+".Note", got.Note, want.Note)
}

func assertCommonResultEq(ctx string, got, want *interopcommon.CommonResult) error {
	if err := assertEq(ctx+".Status", got.Status, want.Status); err != nil {
		return err
	}
	if err := assertEq(ctx+".ProcessedCount", got.ProcessedCount, want.ProcessedCount); err != nil {
		return err
	}
	if err := assertEq(ctx+".TotalScore", got.TotalScore, want.TotalScore); err != nil {
		return err
	}
	if err := assertEq(ctx+".Summary", got.Summary, want.Summary); err != nil {
		return err
	}
	if err := assertStringSliceEq(ctx+".TraceIds", got.TraceIds, want.TraceIds); err != nil {
		return err
	}
	return assertStringInt32MapEq(ctx+".LangCounts", got.LangCounts, want.LangCounts)
}

// 0. tars_ping
func testTarsPing(client *interoptest.ComplexService) error {
	return client.TarsPing()
}

// 1. echoScalars
func testEchoScalars(client *interoptest.ComplexService) error {
	req := makeLeafA()
	var rsp interoptest.LeafDetail
	ret, err := client.EchoScalars(&req, &rsp)
	if err != nil {
		return err
	}
	if err := assertEq("echoScalars.ret", ret, int32(-987654321)); err != nil {
		return err
	}
	expected := makeLeafA()
	expected.IVal = -987654320
	expected.UiVal = 3000000001
	expected.StrVal = "echo:hello-tars-跨语言-🚀"
	return assertLeafEq("echoScalars.rsp", &rsp, &expected)
}

// 2. handleEnumAndConst
func testHandleEnumAndConst(client *interoptest.ComplexService) error {
	// 2a
	var nextA interoptest.StatusCode
	var verA int32
	var nameA string
	retA, err := client.HandleEnumAndConst(interoptest.StatusCode_STATUS_PENDING, 1, &nextA, &verA, &nameA)
	if err != nil {
		return fmt.Errorf("2a: %w", err)
	}
	if err := assertEq("2a.ret", retA, interoptest.StatusCode_STATUS_DEGRADED); err != nil {
		return err
	}
	if err := assertEq("2a.nextStatus", nextA, interoptest.StatusCode_STATUS_DEGRADED); err != nil {
		return err
	}
	if err := assertEq("2a.schemaVersion", verA, interoptest.COMPLEX_SCHEMA_VERSION); err != nil {
		return err
	}
	if err := assertEq("2a.serviceName", nameA, interoptest.COMPLEX_SERVICE_NAME); err != nil {
		return err
	}

	// 2b
	var nextB interoptest.StatusCode
	var verB int32
	var nameB string
	retB, err := client.HandleEnumAndConst(interoptest.StatusCode_STATUS_FAILED, 0, &nextB, &verB, &nameB)
	if err != nil {
		return fmt.Errorf("2b: %w", err)
	}
	if err := assertEq("2b.ret", retB, interoptest.StatusCode_STATUS_FAILED); err != nil {
		return err
	}
	if err := assertEq("2b.nextStatus", nextB, interoptest.StatusCode_STATUS_ARCHIVED); err != nil {
		return err
	}
	if err := assertEq("2b.schemaVersion", verB, interoptest.COMPLEX_SCHEMA_VERSION); err != nil {
		return err
	}
	return assertEq("2b.serviceName", nameB, interoptest.COMPLEX_SERVICE_NAME)
}

// 3. processBinaryAndVectors
func testProcessBinaryAndVectors(client *interoptest.ComplexService) error {
	rawBytes := []int8{0x00, 0x11, 0x7f, -128, -2, -1}
	numbers := []int32{-100, 0, 7, 50000}
	texts := []string{"alpha", "", "中文-γ"}
	leaves := []interoptest.LeafDetail{makeLeafA(), makeLeafB()}

	var reversedBytes []int8
	var doubledNumbers []int32
	var taggedTexts []string
	var outLeaves []interoptest.LeafDetail

	ret, err := client.ProcessBinaryAndVectors(
		rawBytes, numbers, texts, leaves,
		&reversedBytes, &doubledNumbers, &taggedTexts, &outLeaves,
	)
	if err != nil {
		return err
	}
	if err := assertEq("processBinaryAndVectors.ret", ret, int32(15)); err != nil {
		return err
	}
	if err := assertInt8SliceEq("processBinaryAndVectors.reversedBytes", reversedBytes, []int8{-1, -2, -128, 0x7f, 0x11, 0x00}); err != nil {
		return err
	}
	if err := assertInt32SliceEq("processBinaryAndVectors.doubledNumbers", doubledNumbers, []int32{-200, 0, 14, 100000}); err != nil {
		return err
	}
	if err := assertStringSliceEq("processBinaryAndVectors.taggedTexts", taggedTexts, []string{"v:alpha", "v:", "v:中文-γ"}); err != nil {
		return err
	}
	if len(outLeaves) != 2 {
		return fmt.Errorf("processBinaryAndVectors.outLeaves: len got=%d, want=2", len(outLeaves))
	}
	leafA := makeLeafA()
	leafB := makeLeafB()
	if err := assertLeafEq("processBinaryAndVectors.outLeaves[0]", &outLeaves[0], &leafA); err != nil {
		return err
	}
	return assertLeafEq("processBinaryAndVectors.outLeaves[1]", &outLeaves[1], &leafB)
}

// 4. transformNestedMaps
func testTransformNestedMaps(client *interoptest.ComplexService) error {
	strMap := map[string]string{
		"env":   "interop",
		"empty": "",
		"lang":  "4x4",
	}
	groupedMap := map[int32][]string{
		1:  {"a", "b"},
		2:  {"", "中文"},
		99: {"z"},
	}
	leafMap := map[string]interoptest.LeafDetail{
		"k1": makeLeafA(),
		"k2": makeLeafB(),
	}

	var outStrMap map[string]string
	var outGroupedMap map[int32][]string
	var outLeafMap map[string]interoptest.LeafDetail

	ret, err := client.TransformNestedMaps(
		strMap, groupedMap, leafMap,
		&outStrMap, &outGroupedMap, &outLeafMap,
	)
	if err != nil {
		return err
	}
	if err := assertEq("transformNestedMaps.ret", ret, int32(8)); err != nil {
		return err
	}
	expectedStrMap := map[string]string{
		"env":         "interop",
		"empty":       "",
		"lang":        "4x4",
		"server_echo": "ok",
	}
	if err := assertStringMapEq("transformNestedMaps.outStrMap", outStrMap, expectedStrMap); err != nil {
		return err
	}
	if err := assertGroupedMapEq("transformNestedMaps.outGroupedMap", outGroupedMap, groupedMap); err != nil {
		return err
	}
	if len(outLeafMap) != 2 {
		return fmt.Errorf("transformNestedMaps.outLeafMap: len got=%d, want=2", len(outLeafMap))
	}
	leafA := makeLeafA()
	leafB := makeLeafB()
	k1, ok := outLeafMap["k1"]
	if !ok {
		return fmt.Errorf("transformNestedMaps.outLeafMap: missing key \"k1\"")
	}
	if err := assertLeafEq("transformNestedMaps.outLeafMap[\"k1\"]", &k1, &leafA); err != nil {
		return err
	}
	k2, ok := outLeafMap["k2"]
	if !ok {
		return fmt.Errorf("transformNestedMaps.outLeafMap: missing key \"k2\"")
	}
	return assertLeafEq("transformNestedMaps.outLeafMap[\"k2\"]", &k2, &leafB)
}

// 5. processDeepStruct
func testProcessDeepStruct(client *interoptest.ComplexService) error {
	midPrimary := interoptest.MiddleRecord{
		RecordId:    1001,
		Category:    "primary",
		Status:      interoptest.StatusCode_STATUS_PENDING,
		CommonMeta:  makeMetaA(),
		PrimaryLeaf: makeLeafA(),
		ExtraLeaves: []interoptest.LeafDetail{makeLeafB()},
		NamedLeaves: map[string]interoptest.LeafDetail{
			"n1": makeLeafA(),
			"n2": makeLeafB(),
		},
		GroupedLabels: map[int32][]string{
			10: {"p1", "p2"},
			20: {"p3"},
		},
	}
	midHist := interoptest.MiddleRecord{
		RecordId:    1002,
		Category:    "history",
		Status:      interoptest.StatusCode_STATUS_ARCHIVED,
		CommonMeta:  makeMetaB(),
		PrimaryLeaf: makeLeafB(),
		ExtraLeaves: []interoptest.LeafDetail{makeLeafA()},
		NamedLeaves: map[string]interoptest.LeafDetail{
			"h1": makeLeafB(),
		},
		GroupedLabels: map[int32][]string{
			1: {"hist"},
		},
	}
	midIndexed := interoptest.MiddleRecord{
		RecordId:    1003,
		Category:    "index",
		Status:      interoptest.StatusCode_STATUS_DEGRADED,
		CommonMeta:  makeMetaA(),
		PrimaryLeaf: makeLeafA(),
		ExtraLeaves: []interoptest.LeafDetail{},
		NamedLeaves: map[string]interoptest.LeafDetail{
			"i1": makeLeafB(),
		},
		GroupedLabels: map[int32][]string{
			7: {"idx", "七"},
		},
	}

	req := interoptest.RootEnvelope{
		EnvelopeId:     "env-deep-01",
		SchemaVersion:  interoptest.COMPLEX_SCHEMA_VERSION,
		PrimaryRecord:  midPrimary,
		HistoryRecords: []interoptest.MiddleRecord{midHist},
		RecordIndex: map[string]interoptest.MiddleRecord{
			"idx-1": midIndexed,
		},
		EnvelopeMeta: makeMetaA(),
		Tags:         []string{"init", "v3"},
		Note:         "client-note",
	}

	var totalLeafCount int32
	rsp, err := client.ProcessDeepStruct(&req, "srv-checked", &totalLeafCount)
	if err != nil {
		return err
	}
	if err := assertEq("processDeepStruct.totalLeafCount", totalLeafCount, int32(9)); err != nil {
		return err
	}

	expectedPrimary := midPrimary
	expectedPrimary.Status = interoptest.StatusCode_STATUS_ACTIVE
	expected := interoptest.RootEnvelope{
		EnvelopeId:     "env-deep-01",
		SchemaVersion:  interoptest.COMPLEX_SCHEMA_VERSION,
		PrimaryRecord:  expectedPrimary,
		HistoryRecords: []interoptest.MiddleRecord{midHist},
		RecordIndex: map[string]interoptest.MiddleRecord{
			"idx-1": midIndexed,
		},
		EnvelopeMeta: makeMetaA(),
		Tags:         []string{"init", "v3", "srv-checked"},
		Note:         "client-note|srv-checked",
	}
	return assertRootEq("processDeepStruct.rsp", &rsp, &expected)
}

// 6. computeWithOutParams
func testComputeWithOutParams(client *interoptest.ComplexService) error {
	var sumOut int64
	var sequenceOut []int32
	var middleOut interoptest.MiddleRecord
	var rootOut interoptest.RootEnvelope

	ret, err := client.ComputeWithOutParams(17, 5000000000, "calc", &sumOut, &sequenceOut, &middleOut, &rootOut)
	if err != nil {
		return err
	}
	if err := assertEq("computeWithOutParams.ret", ret, "calc=5000000017"); err != nil {
		return err
	}
	if err := assertEq("computeWithOutParams.sumOut", sumOut, int64(5000000017)); err != nil {
		return err
	}
	if err := assertInt32SliceEq("computeWithOutParams.sequenceOut", sequenceOut, []int32{17, 18, 19}); err != nil {
		return err
	}

	expectedLeaf := interoptest.LeafDetail{
		Flag:          true,
		BVal:          7,
		UbVal:         200,
		SVal:          -300,
		UsVal:         40000,
		IVal:          17,
		UiVal:         3000000100,
		LVal:          5000000017,
		FVal:          1.25,
		DVal:          2.5,
		StrVal:        "calc",
		BinaryPayload: []int8{0x01, 0x02, 0x7f, -128, -1},
		OptBool:       true,
		OptNegInt:     -42,
		OptFloat:      2.5,
		OptStr:        "default-leaf",
		OptStatus:     interoptest.StatusCode_STATUS_PENDING,
	}
	expectedMeta := interopcommon.CommonMeta{
		TraceId:     "out-calc",
		SourceLang:  "server",
		TimestampMs: 5000000017,
		Status:      interopcommon.CommonStatus_COMMON_CREATED,
		Priority:    9,
		Headers:     map[string]string{"src": "compute"},
	}
	expectedMiddle := interoptest.MiddleRecord{
		RecordId:      5000000017,
		Category:      "calc",
		Status:        interoptest.StatusCode_STATUS_ACTIVE,
		CommonMeta:    expectedMeta,
		PrimaryLeaf:   expectedLeaf,
		ExtraLeaves:   []interoptest.LeafDetail{expectedLeaf},
		NamedLeaves:   map[string]interoptest.LeafDetail{"primary": expectedLeaf},
		GroupedLabels: map[int32][]string{17: {"calc", "seq"}},
	}
	expectedRoot := interoptest.RootEnvelope{
		EnvelopeId:     "root-calc",
		SchemaVersion:  interoptest.COMPLEX_SCHEMA_VERSION,
		PrimaryRecord:  expectedMiddle,
		HistoryRecords: []interoptest.MiddleRecord{expectedMiddle},
		RecordIndex:    map[string]interoptest.MiddleRecord{"main": expectedMiddle},
		EnvelopeMeta:   expectedMeta,
		Tags:           []string{"calc", "computed"},
		Note:           "computed:calc",
	}

	if err := assertMiddleEq("computeWithOutParams.middleOut", &middleOut, &expectedMiddle); err != nil {
		return err
	}
	return assertRootEq("computeWithOutParams.rootOut", &rootOut, &expectedRoot)
}

// 7. voidWithOutOnly
func testVoidWithOutOnly(client *interoptest.ComplexService) error {
	var resultText string
	var checksumBytes []int8
	if err := client.VoidWithOutOnly("ping", 3, &resultText, &checksumBytes); err != nil {
		return err
	}
	if err := assertEq("voidWithOutOnly.resultText", resultText, "ping-ping-ping"); err != nil {
		return err
	}
	return assertInt8SliceEq("voidWithOutOnly.checksumBytes", checksumBytes, []int8{0x00, 0x03, 0x7f, -128, -1})
}

// 8. checkOptionalDefaults (8a, 8b, 8c)
func testCheckOptionalDefaults(client *interoptest.ComplexService) error {
	// 8a: omitted / default values
	probeA := makeProbeBase()
	var seenBool bool
	var seenNegInt int32
	var seenFloat float32
	var seenStr string
	var seenStatus interoptest.StatusCode

	retA, err := client.CheckOptionalDefaults(&probeA, &seenBool, &seenNegInt, &seenFloat, &seenStr, &seenStatus)
	if err != nil {
		return fmt.Errorf("8a: %w", err)
	}
	if err := assertEq("8a.ret", retA, int32(303)); err != nil {
		return err
	}
	if err := assertEq("8a.seenOptBool", seenBool, true); err != nil {
		return err
	}
	if err := assertEq("8a.seenOptNegInt", seenNegInt, int32(-42)); err != nil {
		return err
	}
	if err := assertFloat32Eq("8a.seenOptFloat", seenFloat, 2.5); err != nil {
		return err
	}
	if err := assertEq("8a.seenOptStr", seenStr, "default-leaf"); err != nil {
		return err
	}
	if err := assertEq("8a.seenOptStatus", seenStatus, interoptest.StatusCode_STATUS_PENDING); err != nil {
		return err
	}

	// 8b: explicit zero/false/empty overrides
	probeB := makeProbeBase()
	probeB.OptBool = false
	probeB.OptNegInt = 0
	probeB.OptFloat = 0.0
	probeB.OptStr = ""
	probeB.OptStatus = interoptest.StatusCode_STATUS_UNKNOWN

	retB, err := client.CheckOptionalDefaults(&probeB, &seenBool, &seenNegInt, &seenFloat, &seenStr, &seenStatus)
	if err != nil {
		return fmt.Errorf("8b: %w", err)
	}
	if err := assertEq("8b.ret", retB, int32(303)); err != nil {
		return err
	}
	if err := assertEq("8b.seenOptBool", seenBool, false); err != nil {
		return err
	}
	if err := assertEq("8b.seenOptNegInt", seenNegInt, int32(0)); err != nil {
		return err
	}
	if err := assertFloat32Eq("8b.seenOptFloat", seenFloat, 0.0); err != nil {
		return err
	}
	if err := assertEq("8b.seenOptStr", seenStr, ""); err != nil {
		return err
	}
	if err := assertEq("8b.seenOptStatus", seenStatus, interoptest.StatusCode_STATUS_UNKNOWN); err != nil {
		return err
	}

	// 8c: explicit custom non-default values
	probeC := makeProbeBase()
	probeC.OptBool = false
	probeC.OptNegInt = 999
	probeC.OptFloat = -7.25
	probeC.OptStr = "custom-opt"
	probeC.OptStatus = interoptest.StatusCode_STATUS_DEGRADED

	retC, err := client.CheckOptionalDefaults(&probeC, &seenBool, &seenNegInt, &seenFloat, &seenStr, &seenStatus)
	if err != nil {
		return fmt.Errorf("8c: %w", err)
	}
	if err := assertEq("8c.ret", retC, int32(303)); err != nil {
		return err
	}
	if err := assertEq("8c.seenOptBool", seenBool, false); err != nil {
		return err
	}
	if err := assertEq("8c.seenOptNegInt", seenNegInt, int32(999)); err != nil {
		return err
	}
	if err := assertFloat32Eq("8c.seenOptFloat", seenFloat, -7.25); err != nil {
		return err
	}
	if err := assertEq("8c.seenOptStr", seenStr, "custom-opt"); err != nil {
		return err
	}
	return assertEq("8c.seenOptStatus", seenStatus, interoptest.StatusCode_STATUS_DEGRADED)
}

// 9. routeByKey
func testRouteByKey(client *interoptest.ComplexService) error {
	routeKey := "shard-alpha-01"
	record := interoptest.MiddleRecord{
		RecordId:    1234567890123,
		Category:    "orders",
		Status:      interoptest.StatusCode_STATUS_ACTIVE,
		CommonMeta:  makeMetaA(),
		PrimaryLeaf: makeLeafA(),
		ExtraLeaves: []interoptest.LeafDetail{makeLeafB()},
		NamedLeaves: map[string]interoptest.LeafDetail{
			"main": makeLeafA(),
		},
		GroupedLabels: map[int32][]string{
			5: {"ord-1", "ord-2"},
		},
	}

	var echoedRouteKey string
	var echoedRecord interoptest.MiddleRecord
	ret, err := client.RouteByKey(routeKey, &record, &echoedRouteKey, &echoedRecord)
	if err != nil {
		return err
	}
	if err := assertEq("routeByKey.ret", ret, int32(137)); err != nil {
		return err
	}
	if err := assertEq("routeByKey.echoedRouteKey", echoedRouteKey, routeKey); err != nil {
		return err
	}
	return assertMiddleEq("routeByKey.echoedRecord", &echoedRecord, &record)
}

// 10. batchAggregateCommon (10a, 10b)
func testBatchAggregateCommon(client *interoptest.ComplexService) error {
	// 10a: all COMMON_OK
	m1 := interopcommon.CommonMeta{
		TraceId:     "t-1",
		SourceLang:  "cpp",
		TimestampMs: 1700000001000,
		Status:      interopcommon.CommonStatus_COMMON_OK,
		Priority:    3,
		Headers:     map[string]string{"a": "1"},
	}
	m2 := interopcommon.CommonMeta{
		TraceId:     "t-2",
		SourceLang:  "go",
		TimestampMs: 1700000005000,
		Status:      interopcommon.CommonStatus_COMMON_OK,
		Priority:    7,
		Headers:     map[string]string{"b": "2"},
	}
	m3 := interopcommon.CommonMeta{
		TraceId:     "t-3",
		SourceLang:  "cpp",
		TimestampMs: 1700000003000,
		Status:      interopcommon.CommonStatus_COMMON_OK,
		Priority:    5,
		Headers:     map[string]string{"c": "3"},
	}

	var latestA interopcommon.CommonMeta
	var overallA interopcommon.CommonStatus
	resA, err := client.BatchAggregateCommon(
		[]interopcommon.CommonMeta{m1, m2, m3},
		interopcommon.CommonStatus_COMMON_CREATED,
		&latestA, &overallA,
	)
	if err != nil {
		return fmt.Errorf("10a: %w", err)
	}
	if err := assertEq("10a.overallStatus", overallA, interopcommon.CommonStatus_COMMON_CREATED); err != nil {
		return err
	}
	if err := assertCommonMetaEq("10a.latestMeta", &latestA, &m2); err != nil {
		return err
	}
	expectedResA := interopcommon.CommonResult{
		Status:         interopcommon.CommonStatus_COMMON_CREATED,
		ProcessedCount: 3,
		TotalScore:     1501,
		Summary:        "count=3,score=1501,tag=interop-common-v1",
		TraceIds:       []string{"t-1", "t-2", "t-3"},
		LangCounts:     map[string]int32{"cpp": 2, "go": 1},
	}
	if err := assertCommonResultEq("10a.result", &resA, &expectedResA); err != nil {
		return err
	}

	// 10b: mixed statuses -> COMMON_PARTIAL
	metaA := makeMetaA()
	metaB := makeMetaB()
	var latestB interopcommon.CommonMeta
	var overallB interopcommon.CommonStatus
	resB, err := client.BatchAggregateCommon(
		[]interopcommon.CommonMeta{metaA, metaB},
		interopcommon.CommonStatus_COMMON_OK,
		&latestB, &overallB,
	)
	if err != nil {
		return fmt.Errorf("10b: %w", err)
	}
	if err := assertEq("10b.overallStatus", overallB, interopcommon.CommonStatus_COMMON_PARTIAL); err != nil {
		return err
	}
	if err := assertCommonMetaEq("10b.latestMeta", &latestB, &metaB); err != nil {
		return err
	}
	expectedResB := interopcommon.CommonResult{
		Status:         interopcommon.CommonStatus_COMMON_PARTIAL,
		ProcessedCount: 2,
		TotalScore:     3001,
		Summary:        "count=2,score=3001,tag=interop-common-v1",
		TraceIds:       []string{"trace-001", "trace-002"},
		LangCounts:     map[string]int32{"client": 1, "worker": 1},
	}
	return assertCommonResultEq("10b.result", &resB, &expectedResB)
}

func parseHostPort(args []string) (string, string, error) {
	switch len(args) {
	case 0:
		return "127.0.0.1", "19102", nil
	case 1:
		if strings.Contains(args[0], ":") {
			return net.SplitHostPort(args[0])
		}
		return args[0], "19102", nil
	default:
		return args[0], args[1], nil
	}
}

func main() {
	host, port, err := parseHostPort(os.Args[1:])
	if err != nil {
		fmt.Fprintf(os.Stderr, "[go-client] invalid address argument: %v\n", err)
		os.Exit(1)
	}

	addr := fmt.Sprintf("%s:%s", host, port)
	obj := fmt.Sprintf("InteropTest.ComplexServer.ComplexObj@tcp -h %s -p %s -t 10000", host, port)

	comm := tars.NewCommunicator()
	client := interoptest.NewComplexServiceClient(obj, comm)
	if os.Getenv("RPC_PUSH") == "1" {
		received := make(chan interoptest.PushNotice, 1)
		client.TarsSetPushCallback(interoptest.NewPushNoticePushCallback(func(msg *interoptest.PushNotice, err error) {
			if err != nil {
				panic(err)
			}
			received <- *msg
		}))
		req, out := makeLeafA(), interoptest.LeafDetail{}
		req.IVal = 42
		req.StrVal = "interop-push-probe"
		if code, err := client.EchoScalars(&req, &out); err != nil || code != req.IVal {
			panic(fmt.Sprintf("push probe: %v %d", err, code))
		}
		select {
		case notice := <-received:
			if notice.Seq != 42 || notice.Text != "push" {
				panic("invalid push")
			}
		case <-time.After(3 * time.Second):
			panic("missing push")
		}
		fmt.Println("RPC_PUSH_OK")
	}

	type testCase struct {
		name string
		fn   func(*interoptest.ComplexService) error
	}

	cases := []testCase{
		{"0. tars_ping", testTarsPing},
		{"1. echoScalars", testEchoScalars},
		{"2. handleEnumAndConst", testHandleEnumAndConst},
		{"3. processBinaryAndVectors", testProcessBinaryAndVectors},
		{"4. transformNestedMaps", testTransformNestedMaps},
		{"5. processDeepStruct", testProcessDeepStruct},
		{"6. computeWithOutParams", testComputeWithOutParams},
		{"7. voidWithOutOnly", testVoidWithOutOnly},
		{"8. checkOptionalDefaults", testCheckOptionalDefaults},
		{"9. routeByKey", testRouteByKey},
		{"10. batchAggregateCommon", testBatchAggregateCommon},
	}

	failed := 0
	for _, tc := range cases {
		if err := tc.fn(client); err != nil {
			fmt.Fprintf(os.Stderr, "[FAIL] %s: %v\n", tc.name, err)
			failed++
		} else {
			fmt.Printf("[PASS] %s\n", tc.name)
		}
	}

	if failed > 0 {
		fmt.Fprintf(os.Stderr, "[go-client] %d/%d checks FAILED against %s\n", failed, len(cases), addr)
		os.Exit(1)
	}

	fmt.Printf("GO_CLIENT_OK %s\n", addr)
}
