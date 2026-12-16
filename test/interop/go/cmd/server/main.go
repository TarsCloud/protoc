package main

import (
	"context"
	"fmt"
	"github.com/TarsCloud/TarsGo/tars/protocol/codec"
	"github.com/TarsCloud/TarsGo/tars/protocol/push"
	"github.com/TarsCloud/TarsGo/tars/protocol/res/requestf"
	"os"
	"strings"

	"github.com/TarsCloud/TarsGo/tars"

	"tars-interop-go/gen/interopcommon"
	"tars-interop-go/gen/interoptest"
)

type ComplexServiceImp struct{ ctx context.Context }

// Bind the per-request context without modifying the generated dispatch interface.
type dispatcher struct{ *interoptest.ComplexService }

func (d dispatcher) Dispatch(ctx context.Context, _ interface{}, req *requestf.RequestPacket, rsp *requestf.ResponsePacket, withContext bool) error {
	return d.ComplexService.Dispatch(ctx, &ComplexServiceImp{ctx: ctx}, req, rsp, false)
}

func cloneBytes(src []int8) []int8 {
	if src == nil {
		return nil
	}
	dst := make([]int8, len(src))
	copy(dst, src)
	return dst
}

func cloneStrings(src []string) []string {
	if src == nil {
		return nil
	}
	dst := make([]string, len(src))
	copy(dst, src)
	return dst
}

func cloneStringMap(src map[string]string) map[string]string {
	if src == nil {
		return nil
	}
	dst := make(map[string]string, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

func cloneCommonMeta(src interopcommon.CommonMeta) interopcommon.CommonMeta {
	dst := src
	dst.Headers = cloneStringMap(src.Headers)
	return dst
}

func cloneLeaf(src interoptest.LeafDetail) interoptest.LeafDetail {
	dst := src
	dst.BinaryPayload = cloneBytes(src.BinaryPayload)
	return dst
}

func cloneMiddle(src interoptest.MiddleRecord) interoptest.MiddleRecord {
	dst := src
	dst.CommonMeta = cloneCommonMeta(src.CommonMeta)
	dst.PrimaryLeaf = cloneLeaf(src.PrimaryLeaf)
	if src.ExtraLeaves != nil {
		dst.ExtraLeaves = make([]interoptest.LeafDetail, len(src.ExtraLeaves))
		for i := range src.ExtraLeaves {
			dst.ExtraLeaves[i] = cloneLeaf(src.ExtraLeaves[i])
		}
	}
	if src.NamedLeaves != nil {
		dst.NamedLeaves = make(map[string]interoptest.LeafDetail, len(src.NamedLeaves))
		for k, v := range src.NamedLeaves {
			dst.NamedLeaves[k] = cloneLeaf(v)
		}
	}
	if src.GroupedLabels != nil {
		dst.GroupedLabels = make(map[int32][]string, len(src.GroupedLabels))
		for k, v := range src.GroupedLabels {
			dst.GroupedLabels[k] = cloneStrings(v)
		}
	}
	return dst
}

func cloneRoot(src interoptest.RootEnvelope) interoptest.RootEnvelope {
	dst := src
	dst.PrimaryRecord = cloneMiddle(src.PrimaryRecord)
	if src.HistoryRecords != nil {
		dst.HistoryRecords = make([]interoptest.MiddleRecord, len(src.HistoryRecords))
		for i := range src.HistoryRecords {
			dst.HistoryRecords[i] = cloneMiddle(src.HistoryRecords[i])
		}
	}
	if src.RecordIndex != nil {
		dst.RecordIndex = make(map[string]interoptest.MiddleRecord, len(src.RecordIndex))
		for k, v := range src.RecordIndex {
			dst.RecordIndex[k] = cloneMiddle(v)
		}
	}
	dst.EnvelopeMeta = cloneCommonMeta(src.EnvelopeMeta)
	dst.Tags = cloneStrings(src.Tags)
	return dst
}

func countLeaves(m *interoptest.MiddleRecord) int32 {
	return 1 + int32(len(m.ExtraLeaves)) + int32(len(m.NamedLeaves))
}

// 1. echoScalars
func (imp *ComplexServiceImp) EchoScalars(req *interoptest.LeafDetail, rsp *interoptest.LeafDetail) (int32, error) {
	if req.StrVal == "interop-push-probe" {
		buf := codec.NewBuffer()
		notice := interoptest.PushNotice{Seq: req.IVal, Text: "push"}
		if err := notice.WriteTo(buf); err != nil {
			return 0, err
		}
		if err := push.Send(imp.ctx, buf.ToBytes()); err != nil {
			return 0, err
		}
	}
	if req.StrVal == "interop-oneway-probe" {
		fmt.Fprintln(os.Stderr, "RPC_ONEWAY_EXECUTED")
	}
	*rsp = cloneLeaf(*req)
	rsp.IVal = req.IVal + 1
	rsp.UiVal = req.UiVal + 1
	rsp.StrVal = "echo:" + req.StrVal
	return req.IVal, nil
}

// 2. handleEnumAndConst
func (imp *ComplexServiceImp) HandleEnumAndConst(
	inputStatus interoptest.StatusCode,
	step int32,
	nextStatus *interoptest.StatusCode,
	schemaVersion *int32,
	serviceName *string,
) (interoptest.StatusCode, error) {
	var next interoptest.StatusCode
	switch inputStatus {
	case interoptest.StatusCode_STATUS_UNKNOWN:
		next = interoptest.StatusCode_STATUS_ACTIVE
	case interoptest.StatusCode_STATUS_ACTIVE:
		next = interoptest.StatusCode_STATUS_PENDING
	case interoptest.StatusCode_STATUS_PENDING:
		next = interoptest.StatusCode_STATUS_DEGRADED
	case interoptest.StatusCode_STATUS_DEGRADED:
		next = interoptest.StatusCode_STATUS_FAILED
	case interoptest.StatusCode_STATUS_FAILED:
		next = interoptest.StatusCode_STATUS_ARCHIVED
	default:
		next = interoptest.StatusCode_STATUS_UNKNOWN
	}

	*nextStatus = next
	*schemaVersion = interoptest.COMPLEX_SCHEMA_VERSION
	*serviceName = interoptest.COMPLEX_SERVICE_NAME

	if step > 0 {
		return next, nil
	}
	return inputStatus, nil
}

// 3. processBinaryAndVectors
func (imp *ComplexServiceImp) ProcessBinaryAndVectors(
	rawBytes []int8,
	numbers []int32,
	texts []string,
	leaves []interoptest.LeafDetail,
	reversedBytes *[]int8,
	doubledNumbers *[]int32,
	taggedTexts *[]string,
	outLeaves *[]interoptest.LeafDetail,
) (int32, error) {
	rev := make([]int8, len(rawBytes))
	for i := range rawBytes {
		rev[len(rawBytes)-1-i] = rawBytes[i]
	}
	*reversedBytes = rev

	doubled := make([]int32, len(numbers))
	for i, n := range numbers {
		doubled[i] = n * 2
	}
	*doubledNumbers = doubled

	tagged := make([]string, len(texts))
	for i, s := range texts {
		tagged[i] = "v:" + s
	}
	*taggedTexts = tagged

	copiedLeaves := make([]interoptest.LeafDetail, len(leaves))
	for i := range leaves {
		copiedLeaves[i] = cloneLeaf(leaves[i])
	}
	*outLeaves = copiedLeaves

	return int32(len(rawBytes) + len(numbers) + len(texts) + len(leaves)), nil
}

// 4. transformNestedMaps
func (imp *ComplexServiceImp) TransformNestedMaps(
	strMap map[string]string,
	groupedMap map[int32][]string,
	leafMap map[string]interoptest.LeafDetail,
	outStrMap *map[string]string,
	outGroupedMap *map[int32][]string,
	outLeafMap *map[string]interoptest.LeafDetail,
) (int32, error) {
	outStr := make(map[string]string, len(strMap)+1)
	for k, v := range strMap {
		outStr[k] = v
	}
	outStr["server_echo"] = "ok"
	*outStrMap = outStr

	outGrouped := make(map[int32][]string, len(groupedMap))
	for k, v := range groupedMap {
		outGrouped[k] = cloneStrings(v)
	}
	*outGroupedMap = outGrouped

	outLeaf := make(map[string]interoptest.LeafDetail, len(leafMap))
	for k, v := range leafMap {
		outLeaf[k] = cloneLeaf(v)
	}
	*outLeafMap = outLeaf

	return int32(len(strMap) + len(groupedMap) + len(leafMap)), nil
}

// 5. processDeepStruct
func (imp *ComplexServiceImp) ProcessDeepStruct(
	req *interoptest.RootEnvelope,
	serverTag string,
	totalLeafCount *int32,
) (interoptest.RootEnvelope, error) {
	rsp := cloneRoot(*req)
	rsp.Tags = append(rsp.Tags, serverTag)
	rsp.Note = req.Note + "|" + serverTag
	rsp.PrimaryRecord.Status = interoptest.StatusCode_STATUS_ACTIVE

	total := countLeaves(&req.PrimaryRecord)
	for i := range req.HistoryRecords {
		total += countLeaves(&req.HistoryRecords[i])
	}
	for _, rec := range req.RecordIndex {
		r := rec
		total += countLeaves(&r)
	}
	*totalLeafCount = total

	return rsp, nil
}

// 6. computeWithOutParams
func (imp *ComplexServiceImp) ComputeWithOutParams(
	baseInt int32,
	deltaLong int64,
	label string,
	sumOut *int64,
	sequenceOut *[]int32,
	middleOut *interoptest.MiddleRecord,
	rootOut *interoptest.RootEnvelope,
) (string, error) {
	sum := int64(baseInt) + deltaLong
	*sumOut = sum
	*sequenceOut = []int32{baseInt, baseInt + 1, baseInt + 2}

	computedLeaf := interoptest.LeafDetail{
		Flag:          true,
		BVal:          7,
		UbVal:         200,
		SVal:          -300,
		UsVal:         40000,
		IVal:          baseInt,
		UiVal:         3000000100,
		LVal:          sum,
		FVal:          1.25,
		DVal:          2.5,
		StrVal:        label,
		BinaryPayload: []int8{0x01, 0x02, 0x7f, -128, -1},
		OptBool:       true,
		OptNegInt:     -42,
		OptFloat:      2.5,
		OptStr:        "default-leaf",
		OptStatus:     interoptest.StatusCode_STATUS_PENDING,
	}

	computedMeta := interopcommon.CommonMeta{
		TraceId:     "out-" + label,
		SourceLang:  "server",
		TimestampMs: sum,
		Status:      interopcommon.CommonStatus_COMMON_CREATED,
		Priority:    9,
		Headers:     map[string]string{"src": "compute"},
	}

	mid := interoptest.MiddleRecord{
		RecordId:      sum,
		Category:      label,
		Status:        interoptest.StatusCode_STATUS_ACTIVE,
		CommonMeta:    cloneCommonMeta(computedMeta),
		PrimaryLeaf:   cloneLeaf(computedLeaf),
		ExtraLeaves:   []interoptest.LeafDetail{cloneLeaf(computedLeaf)},
		NamedLeaves:   map[string]interoptest.LeafDetail{"primary": cloneLeaf(computedLeaf)},
		GroupedLabels: map[int32][]string{baseInt: {label, "seq"}},
	}
	*middleOut = mid

	*rootOut = interoptest.RootEnvelope{
		EnvelopeId:     "root-" + label,
		SchemaVersion:  interoptest.COMPLEX_SCHEMA_VERSION,
		PrimaryRecord:  cloneMiddle(mid),
		HistoryRecords: []interoptest.MiddleRecord{cloneMiddle(mid)},
		RecordIndex:    map[string]interoptest.MiddleRecord{"main": cloneMiddle(mid)},
		EnvelopeMeta:   cloneCommonMeta(computedMeta),
		Tags:           []string{label, "computed"},
		Note:           "computed:" + label,
	}

	return fmt.Sprintf("%s=%d", label, sum), nil
}

// 7. voidWithOutOnly
func (imp *ComplexServiceImp) VoidWithOutOnly(
	inputKey string,
	repeatCount int32,
	resultText *string,
	checksumBytes *[]int8,
) error {
	if repeatCount <= 0 {
		*resultText = ""
	} else {
		parts := make([]string, repeatCount)
		for i := int32(0); i < repeatCount; i++ {
			parts[i] = inputKey
		}
		*resultText = strings.Join(parts, "-")
	}
	*checksumBytes = []int8{0x00, int8(repeatCount & 0x7f), 0x7f, -128, -1}
	return nil
}

// 8. checkOptionalDefaults
func (imp *ComplexServiceImp) CheckOptionalDefaults(
	probe *interoptest.LeafDetail,
	seenOptBool *bool,
	seenOptNegInt *int32,
	seenOptFloat *float32,
	seenOptStr *string,
	seenOptStatus *interoptest.StatusCode,
) (int32, error) {
	*seenOptBool = probe.OptBool
	*seenOptNegInt = probe.OptNegInt
	*seenOptFloat = probe.OptFloat
	*seenOptStr = probe.OptStr
	*seenOptStatus = probe.OptStatus
	return probe.IVal, nil
}

// 9. routeByKey
func (imp *ComplexServiceImp) RouteByKey(
	routeKey string,
	record *interoptest.MiddleRecord,
	echoedRouteKey *string,
	echoedRecord *interoptest.MiddleRecord,
) (int32, error) {
	*echoedRouteKey = routeKey
	*echoedRecord = cloneMiddle(*record)
	return int32(len(routeKey)) + int32(record.RecordId%1000), nil
}

// 10. batchAggregateCommon
func (imp *ComplexServiceImp) BatchAggregateCommon(
	batch []interopcommon.CommonMeta,
	targetStatus interopcommon.CommonStatus,
	latestMeta *interopcommon.CommonMeta,
	overallStatus *interopcommon.CommonStatus,
) (interopcommon.CommonResult, error) {
	processedCount := int32(len(batch))
	totalScore := int64(interopcommon.COMMON_PROTOCOL_VERSION)
	traceIds := make([]string, 0, len(batch))
	langCounts := make(map[string]int32)

	allOk := true
	var latest interopcommon.CommonMeta
	latest.ResetDefault()
	hasLatest := false

	for _, item := range batch {
		totalScore += int64(item.Priority) * 100
		traceIds = append(traceIds, item.TraceId)
		langCounts[item.SourceLang]++
		if !hasLatest || item.TimestampMs >= latest.TimestampMs {
			latest = cloneCommonMeta(item)
			hasLatest = true
		}
		if item.Status != interopcommon.CommonStatus_COMMON_OK {
			allOk = false
		}
	}

	*latestMeta = latest

	var overall interopcommon.CommonStatus
	if len(batch) == 0 {
		overall = interopcommon.CommonStatus_COMMON_FAILED
	} else if allOk {
		overall = targetStatus
	} else {
		overall = interopcommon.CommonStatus_COMMON_PARTIAL
	}
	*overallStatus = overall

	summary := fmt.Sprintf("count=%d,score=%d,tag=%s", processedCount, totalScore, interopcommon.COMMON_NAMESPACE_TAG)
	return interopcommon.CommonResult{
		Status:         overall,
		ProcessedCount: processedCount,
		TotalScore:     totalScore,
		Summary:        summary,
		TraceIds:       traceIds,
		LangCounts:     langCounts,
	}, nil
}

func main() {
	cfg := tars.GetServerConfig()
	if cfg == nil || cfg.App == "" || cfg.Server == "" {
		fmt.Fprintln(os.Stderr, "[go-server] error: server config not loaded; pass --config=<path>")
		os.Exit(1)
	}

	imp := new(ComplexServiceImp)
	app := interoptest.NewComplexService()
	servantObj := cfg.App + "." + cfg.Server + ".ComplexObj"
	tars.AddServant(dispatcher{app}, imp, servantObj)

	fmt.Printf("[go-server] starting servant %s\n", servantObj)
	tars.Run()
}
