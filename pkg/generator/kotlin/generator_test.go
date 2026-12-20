package kotlin

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/TarsCloud/protoc/pkg/ast"
	"github.com/TarsCloud/protoc/pkg/parser"
)

func TestGenerateKotlinPrimitivesUnsignedConstsEnums(t *testing.T) {
	idl := `
module DemoApp
{
	enum Status
	{
		OK = 0,
		ERROR = 1,
		RETRY = 10
	};

	const int MAX_COUNT = 100;
	const long BIG_NUM = 9999999999;
	const unsigned byte MAX_UBYTE = 255;
	const unsigned short MAX_USHORT = 65535;
	const unsigned int MAX_UINT = 4294967295;
	const float RATIO = 1.5;
	const double WHOLE_DOUBLE = 42;
	const bool ENABLED = true;
	const string TAG = "price is $100";
	const Status DEFAULT_STATUS = OK;

	struct ScalarBox
	{
		0 require bool flag = true;
		1 require byte sbyte = -5;
		2 require unsigned byte ubyteVal = 200;
		3 require short sshort = -10;
		4 require unsigned short ushortVal = 50000;
		5 require int sint = -42;
		6 require unsigned int uintVal = 3000000000;
		7 require long slong = -9999999999;
		8 require float sfloat = -1.5;
		9 require double sdouble = 7;
		10 optional string label = "hello $world";
		11 optional Status status = RETRY;
		12 optional Status unsetStatus;
	};
};
`
	doc := mustParseIDL(t, idl, "scalar.tars")

	gen := NewGenerator("")
	gen.SetPackagePrefix("com.qq.tars.test.")
	files, err := gen.GenerateFiles(doc, "scalar")
	if err != nil {
		t.Fatalf("GenerateFiles failed: %v", err)
	}

	// 1. Constants object
	constsCode := mustGetFile(t, files, "com/qq/tars/test/demoapp/DemoAppConsts.kt")
	for _, want := range []string{
		"package com.qq.tars.test.demoapp",
		"object DemoAppConsts {",
		"const val MAX_COUNT: Int = 100",
		"const val BIG_NUM: Long = 9999999999L",
		"const val MAX_UBYTE: Short = 255",
		"const val MAX_USHORT: Int = 65535",
		"const val MAX_UINT: Long = 4294967295L",
		"const val RATIO: Float = 1.5f",
		"const val WHOLE_DOUBLE: Double = 42.0",
		"const val ENABLED: Boolean = true",
		`const val TAG: String = "price is \$100"`,
		"@JvmField",
		"val DEFAULT_STATUS: Int = Status.OK.value()",
	} {
		if !strings.Contains(constsCode, want) {
			t.Errorf("DemoAppConsts.kt missing %q\n%s", want, constsCode)
		}
	}

	// 2. Enum class
	enumCode := mustGetFile(t, files, "com/qq/tars/test/demoapp/Status.kt")
	for _, want := range []string{
		"enum class Status(private val value: Int) {",
		"OK(0),",
		"ERROR(1),",
		"RETRY(10);",
		"fun value(): Int = value",
		"companion object {",
		"@JvmStatic",
		"fun convert(v: Int): Status? = values().firstOrNull { it.value == v }",
	} {
		if !strings.Contains(enumCode, want) {
			t.Errorf("Status.kt missing %q\n%s", want, enumCode)
		}
	}

	// 3. Struct with all primitives, unsigned widening, negative defaults, and enum defaults
	boxCode := mustGetFile(t, files, "com/qq/tars/test/demoapp/ScalarBox.kt")
	for _, want := range []string{
		"@TarsStruct",
		"data class ScalarBox @JvmOverloads constructor(",
		"var flag: Boolean = true,",
		"var sbyte: Byte = (-5).toByte(),",
		"var ubyteVal: Short = 200.toShort(),",
		"var sshort: Short = (-10).toShort(),",
		"var ushortVal: Int = 50000,",
		"var sint: Int = -42,",
		"var uintVal: Long = 3000000000L,",
		"var slong: Long = -9999999999L,",
		"var sfloat: Float = -1.5f,",
		"var sdouble: Double = 7.0,",
		`var label: String = "hello \$world",`,
		"var status: Int = Status.RETRY.value(),",
		"var unsetStatus: Int = 0",
		"override fun newInit(): TarsStructBase = ScalarBox()",
		"override fun writeTo(_os: TarsOutputStream)",
		"override fun readFrom(_is: TarsInputStream)",
		"override fun display(_sb: StringBuilder, _level: Int)",
		"override fun displaySimple(_sb: StringBuilder, _level: Int)",
	} {
		if !strings.Contains(boxCode, want) {
			t.Errorf("ScalarBox.kt missing %q\n%s", want, boxCode)
		}
	}

	// Double literals must NEVER use Java's invalid `D` suffix in Kotlin
	if strings.Contains(boxCode, "0D") || strings.Contains(boxCode, "7D") {
		t.Errorf("ScalarBox.kt contains invalid Kotlin Double suffix 'D':\n%s", boxCode)
	}

	assertNoForbiddenRefsInMap(t, files)
}

func TestGenerateKotlinThreeLevelNestedStructsContainersAndFixedArrays(t *testing.T) {
	idl := `
module DeepApp
{
	enum Level
	{
		LOW = 0,
		HIGH = 1
	};

	struct EmptyStruct
	{
	};

	struct Level1Leaf
	{
		0 require int leafId;
		1 optional string note = "leaf";
		2 optional vector<byte> payload;
		3 require byte header[16];
		4 optional int scores[4];
	};

	struct Level2Middle
	{
		0 require int recordId;
		1 require string category;
		2 require Level1Leaf primaryLeaf;
		3 optional Level1Leaf optionalLeaf;
		4 optional Level level = HIGH;
		5 optional vector<Level1Leaf> leafList;
		6 optional map<string, Level1Leaf> leafMap;
		7 optional map<int, vector<string>> tagGroups;
		8 optional map<string, string> attrs;
		9 optional vector<vector<byte>> chunks;
	};

	key[Level2Middle, recordId, category];

	struct Level3Root
	{
		0 require Level2Middle middle;
		1 optional vector<Level2Middle> middleList;
		2 optional map<string, Level2Middle> middleMap;
		3 optional Level3Root parent;
	};
};
`
	doc := mustParseIDL(t, idl, "deep.tars")

	gen := NewGenerator("")
	gen.SetPackagePrefix("com.example")
	files, err := gen.GenerateFiles(doc, "deep")
	if err != nil {
		t.Fatalf("GenerateFiles failed: %v", err)
	}

	// Empty struct must emit regular `class`, NOT invalid Kotlin `data class EmptyStruct()`
	emptyCode := mustGetFile(t, files, "com/example/deepapp/EmptyStruct.kt")
	if strings.Contains(emptyCode, "data class EmptyStruct") {
		t.Errorf("EmptyStruct must not be a data class (0 constructor params is invalid Kotlin):\n%s", emptyCode)
	}
	if !strings.Contains(emptyCode, "class EmptyStruct : TarsStructBase()") {
		t.Errorf("EmptyStruct.kt missing regular class declaration:\n%s", emptyCode)
	}

	// Level 1: ByteArray, fixed-size arrays, ByteArray contentToString
	leafCode := mustGetFile(t, files, "com/example/deepapp/Level1Leaf.kt")
	for _, want := range []string{
		"var payload: ByteArray = ByteArray(0),",
		"var header: ByteArray = ByteArray(16),",
		"var scores: MutableList<Int> = MutableList(4) { 0 }",
		"this.header = _is.read(cache_header, 3, true) ?: ByteArray(16)",
		"_is.read(cache_payload, 2, false)?.let { this.payload = it }",
		"_is.readArray(cache_scores, 4, false)?.let { this.scores = it }",
		"this.payload.contentToString()",
		"private val cache_payload: ByteArray = byteArrayOf(0.toByte())",
		"private val cache_scores: MutableList<Int> = arrayListOf<Int>(0)",
	} {
		if !strings.Contains(leafCode, want) {
			t.Errorf("Level1Leaf.kt missing %q\n%s", want, leafCode)
		}
	}

	// Level 2: required vs optional nested struct, key[...] Comparable/equals/hashCode, nested maps/vectors
	midCode := mustGetFile(t, files, "com/example/deepapp/Level2Middle.kt")
	for _, want := range []string{
		") : TarsStructBase(), Comparable<Level2Middle> {",
		"var primaryLeaf: Level1Leaf = Level1Leaf(),",
		"var optionalLeaf: Level1Leaf? = null,",
		"var leafList: MutableList<Level1Leaf> = mutableListOf(),",
		"var leafMap: MutableMap<String, Level1Leaf> = mutableMapOf(),",
		"var tagGroups: MutableMap<Int, MutableList<String>> = mutableMapOf(),",
		"var attrs: MutableMap<String, String> = mutableMapOf(),",
		"var chunks: MutableList<ByteArray> = mutableListOf()",
		"this.optionalLeaf?.let { _os.write(it, 3) }",
		"this.primaryLeaf = _is.read(cache_primaryLeaf, 2, true) as Level1Leaf",
		"this.optionalLeaf = _is.read(cache_optionalLeaf, 3, false) as? Level1Leaf",
		"this.attrs = _is.readStringMap(8, false)",
		"this.tagGroups = _is.readMap(cache_tagGroups, 7, false)",
		"override fun compareTo(other: Level2Middle): Int",
		"TarsUtil.compareTo(this.recordId, other.recordId)",
		"TarsUtil.compareTo(this.category, other.category)",
		"TarsUtil.equals(this.recordId, other.recordId) &&\n            TarsUtil.equals(this.category, other.category)",
		"private val cache_tagGroups: MutableMap<Int, MutableList<String>> = hashMapOf<Int, MutableList<String>>(0 to arrayListOf<String>(\"\"))",
		"private val cache_chunks: MutableList<ByteArray> = arrayListOf<ByteArray>(byteArrayOf(0.toByte()))",
	} {
		if !strings.Contains(midCode, want) {
			t.Errorf("Level2Middle.kt missing %q\n%s", want, midCode)
		}
	}
	// Keyed struct hashCode must only hash key fields (not leafList)
	hashIdx := strings.Index(midCode, "override fun hashCode()")
	toStrIdx := strings.Index(midCode, "override fun toString()")
	if hashIdx < 0 || toStrIdx < hashIdx {
		t.Fatalf("failed to locate hashCode() in Level2Middle.kt")
	}
	hashBody := midCode[hashIdx:toStrIdx]
	if strings.Contains(hashBody, "leafList") {
		t.Errorf("keyed struct hashCode() must only include key[...] fields:\n%s", hashBody)
	}

	// Level 3: 3rd level nesting + self-referential optional parent (no infinite recursion in default ctor!)
	rootCode := mustGetFile(t, files, "com/example/deepapp/Level3Root.kt")
	for _, want := range []string{
		"var middle: Level2Middle = Level2Middle(),",
		"var middleList: MutableList<Level2Middle> = mutableListOf(),",
		"var middleMap: MutableMap<String, Level2Middle> = mutableMapOf(),",
		"var parent: Level3Root? = null",
		"this.parent?.let { _os.write(it, 3) }",
		"private val cache_middleMap: MutableMap<String, Level2Middle> = hashMapOf<String, Level2Middle>(\"\" to Level2Middle())",
	} {
		if !strings.Contains(rootCode, want) {
			t.Errorf("Level3Root.kt missing %q\n%s", want, rootCode)
		}
	}

	assertNoForbiddenRefsInMap(t, files)
}

func TestGenerateKotlinZeroReflectionClientServerAndCoroutines(t *testing.T) {
	idl := `
module FullApp
{
	enum Color
	{
		RED = 1,
		GREEN = 2
	};

	struct Item
	{
		0 require int id;
		1 optional string name = "item";
		2 optional vector<byte> raw;
		3 optional Color color = RED;
	};

	interface FullService
	{
		void ping();
		void voidWithOut(int a, out string msg, out vector<byte> data);
		int echoAll(
			Item req,
			vector<byte> rawIn,
			vector<int> nums,
			map<string, string> strMap,
			map<int, Item> itemMap,
			Color c,
			unsigned byte ub,
			unsigned short us,
			unsigned int ui,
			out Item rsp,
			out vector<byte> rawOut,
			out vector<Item> itemsOut,
			out map<string, string> strMapOut,
			out map<int, Item> itemMapOut,
			out Color colorOut
		);
		string routedCall(routekey long userId, out string detail, string suffix);
		vector<byte> fetchBytes(int limit);
		bool checkFlag();
	};
};
`
	doc := mustParseIDL(t, idl, "full.tars")

	outDir := t.TempDir()
	gen := NewGenerator(outDir)
	gen.SetPackagePrefix("com.qq.tars.gen.")
	if err := gen.SetMode(ModeAll); err != nil {
		t.Fatalf("SetMode failed: %v", err)
	}
	if err := gen.Generate(doc, "full"); err != nil {
		t.Fatalf("Generate failed: %v", err)
	}

	pkgDir := filepath.Join(outDir, "com", "qq", "tars", "gen", "fullapp")

	// 1. All 7 files exist on disk
	expectedFiles := []string{
		"Color.kt",
		"Item.kt",
		"FullServicePrx.kt",
		"FullServicePrxProxy.kt",
		"FullServicePrxCallback.kt",
		"FullServiceServant.kt",
		"FullServiceServantDispatcher.kt",
	}
	for _, f := range expectedFiles {
		if _, err := os.Stat(filepath.Join(pkgDir, f)); err != nil {
			t.Fatalf("expected %s to exist: %v", f, err)
		}
	}

	// 2. Prx interface + coroutine suspend extensions
	prxCode := mustReadFile(t, filepath.Join(pkgDir, "FullServicePrx.kt"))
	for _, want := range []string{
		"@Servant",
		"interface FullServicePrx {",
		"val PROXY: TarsProxyDescriptor<FullServicePrx> =",
		"TarsProxyDescriptor.of(FullServicePrx::class.java, ::FullServicePrxProxy)",
		"fun ping()",
		"fun promise_ping(): CompletableFuture<Void?>",
		"fun promise_fetchBytes(@TarsMethodParameter(name = \"limit\") limit: Int): CompletableFuture<ByteArray>",
		"fun promise_checkFlag(): CompletableFuture<Boolean>",
		"@TarsRouteKey @TarsMethodParameter(name = \"userId\") userId: Long",
		"@TarsHolder(name = \"detail\") detail: Holder<String>",
		"fun async_routedCall(@TarsCallback callback: FullServicePrxCallback?, @TarsRouteKey @TarsMethodParameter(name = \"userId\") userId: Long, @TarsMethodParameter(name = \"suffix\") suffix: String)",
		"import kotlin.coroutines.suspendCoroutine",
		"suspend fun FullServicePrx.pingAsync(ctx: Map<String, String>? = null): Unit = suspendCoroutine",
		"suspend fun FullServicePrx.routedCallAsync(userId: Long, detail: Holder<String>, suffix: String, ctx: Map<String, String>? = null): String = suspendCoroutine",
		"if (_tars_ex is CompletionException && _tars_ex.cause != null) _tars_ex.cause!! else _tars_ex",
	} {
		if !strings.Contains(prxCode, want) {
			t.Errorf("FullServicePrx.kt missing %q\n%s", want, prxCode)
		}
	}

	// 3. Coroutines=false disables suspend extensions and coroutine imports
	noCoroGen := NewGenerator("")
	noCoroGen.SetPackagePrefix("com.qq.tars.gen.")
	noCoroGen.SetCoroutines(false)
	noCoroFiles, err := noCoroGen.GenerateFiles(doc, "full")
	if err != nil {
		t.Fatalf("GenerateFiles (coroutines=false) failed: %v", err)
	}
	noCoroPrx := mustGetFile(t, noCoroFiles, "com/qq/tars/gen/fullapp/FullServicePrx.kt")
	if strings.Contains(noCoroPrx, "suspend fun") || strings.Contains(noCoroPrx, "kotlin.coroutines") {
		t.Errorf("coroutines=false must not emit suspend functions or coroutine imports:\n%s", noCoroPrx)
	}

	// 4. PrxProxy zero-reflection static encoding/decoding
	proxyCode := mustReadFile(t, filepath.Join(pkgDir, "FullServicePrxProxy.kt"))
	for _, want := range []string{
		"class FullServicePrxProxy(invoker: TarsProxyInvoker) : AbstractTarsProxy(invoker), FullServicePrx {",
		// 0-param void sync & promise pass null writer & null reader
		`this.invoker.invokeSync<Void?>("ping", null, null, _tars_ctx)`,
		`return this.invoker.invokePromise<Void?>("ping", null, null, _tars_ctx)`,
		// async oneway null check
		"val _tars_onSuccess: Consumer<TarsInputStream>? = if (_tars_cb == null) null else Consumer { _ ->",
		"_tars_cb.callback_ping()",
		// voidWithOut reader returns null (Void?)
		"val _tars_reader = TarsBodyReader<Void?> { _tars_is ->",
		"null",
		// routedCall tag 1 (in + routekey), tag 2 (out), tag 3 (in)
		"withRouteKey(_tars_ctx, _tars_p1)",
		"_tars_os.write(_tars_p1, 1)",
		"_tars_os.write(_tars_p3, 3)",
		`val _tars_o2: String = _tars_is.read("", 2, false)`,
		"_tars_cb.callback_routedCall(_tars_ret, _tars_o2)",
		// safe non-null fallbacks on invokeSync
		`return this.invoker.invokeSync<Boolean>("checkFlag", null, _tars_reader, _tars_ctx) ?: false`,
		`return this.invoker.invokeSync<ByteArray>("fetchBytes", _tars_writer, _tars_reader, _tars_ctx) ?: ByteArray(0)`,
		// safe out-holder write
		"(_tars_p10 as Holder<*>).value?.let { _tars_os.write(it, 10) }",
	} {
		if !strings.Contains(proxyCode, want) {
			t.Errorf("FullServicePrxProxy.kt missing %q\n%s", want, proxyCode)
		}
	}

	// 5. PrxCallback abstract class
	cbCode := mustReadFile(t, filepath.Join(pkgDir, "FullServicePrxCallback.kt"))
	for _, want := range []string{
		"abstract class FullServicePrxCallback : TarsAbstractCallback() {",
		"abstract fun callback_ping()",
		"abstract fun callback_voidWithOut(msg: String, data: ByteArray)",
		"abstract fun callback_routedCall(ret: String, detail: String)",
		"abstract fun callback_fetchBytes(ret: ByteArray)",
		"abstract fun callback_checkFlag(ret: Boolean)",
	} {
		if !strings.Contains(cbCode, want) {
			t.Errorf("FullServicePrxCallback.kt missing %q\n%s", want, cbCode)
		}
	}

	// 6. Servant interface
	servantCode := mustReadFile(t, filepath.Join(pkgDir, "FullServiceServant.kt"))
	for _, want := range []string{
		"@Servant",
		"interface FullServiceServant : TarsDispatchableServant {",
		"override fun _tarsDispatcher(): TarsServantDispatcher<FullServiceServant> =",
		"FullServiceServantDispatcher(this)",
		"override fun _tarsDispatcher(target: Any?): TarsServantDispatcher<FullServiceServant> =",
		"FullServiceServantDispatcher(target as FullServiceServant)",
	} {
		if !strings.Contains(servantCode, want) {
			t.Errorf("FullServiceServant.kt missing %q\n%s", want, servantCode)
		}
	}

	// 7. ServantDispatcher zero-reflection static dispatch
	dispCode := mustReadFile(t, filepath.Join(pkgDir, "FullServiceServantDispatcher.kt"))
	for _, want := range []string{
		"class FullServiceServantDispatcher(",
		") : TarsServantDispatcher<FullServiceServant> {",
		"override fun apiClass(): Class<FullServiceServant> = FullServiceServant::class.java",
		"override fun servantImpl(): FullServiceServant = _tars_impl",
		"@Throws(Throwable::class)",
		"override fun dispatch(",
		`val _tars_func = _tars_req.getFunctionName() ?: return TarsServantDispatcher.NO_FUNC`,
		`"ping" -> {`,
		"_tars_impl.ping()",
		`"voidWithOut" -> {`,
		`val _tars_p2: Holder<String> = Holder(_tars_is.read("", 2, false))`,
		`val _tars_p3: Holder<ByteArray> = Holder((_tars_is.read(null as ByteArray?, 3, false) ?: ByteArray(0)))`,
		`(_tars_p2 as Holder<*>).value?.let { _tars_os.write(it, 2) }`,
		`(_tars_p3 as Holder<*>).value?.let { _tars_os.write(it, 3) }`,
		`"echoAll" -> {`,
		"_tars_is.read(0.toShort(), 7, false)",
		"_tars_is.read(0, 8, false)",
		"_tars_is.read(0L, 9, false)",
		"val _tars_p10: Holder<Item> = Holder(((_tars_is.read(_tars_cache_2_p10, 10, false) as? Item) ?: Item()))",
		"val _tars_p12: Holder<MutableList<Item>> = Holder((_tars_is.readArray(_tars_cache_2_p12, 12, false) ?: mutableListOf()))",
		"val _tars_p13: Holder<MutableMap<String, String>> = Holder(_tars_is.readStringMap(13, false))",
		"val _tars_p14: Holder<MutableMap<Int, Item>> = Holder(_tars_is.readMap(_tars_cache_2_p14, 14, false))",
		"val _tars_p15: Holder<Int> = Holder(_tars_is.read(0, 15, false))",
		`"routedCall" -> {`,
		"_tars_req.notifyRouteKey(_tars_p1)",
		"if (_tars_resp != null && _tars_resp.isAsyncMode()) {",
		"_tars_os.write(_tars_ret, 0)",
		"else -> TarsServantDispatcher.NO_FUNC",
	} {
		if !strings.Contains(dispCode, want) {
			t.Errorf("FullServiceServantDispatcher.kt missing %q\n%s", want, dispCode)
		}
	}

	assertNoForbiddenRefsInDir(t, pkgDir)
}

func TestGenerateKotlinModesAndOptions(t *testing.T) {
	idl := `
module tars
{
	struct EndpointF
	{
		0 require string host;
		1 require int port;
	};

	interface QueryF
	{
		vector<EndpointF> findObjectById(string id);
	};
};
`
	doc := mustParseIDL(t, idl, "QueryF.tars")

	// Client mode with exact package override via ApplyOptions
	clientGen := NewGenerator("")
	if err := clientGen.ApplyOptions(map[string]string{
		"package":    "com.qq.tars.support.query.prx",
		"mode":       "client",
		"coroutines": "false",
	}); err != nil {
		t.Fatalf("ApplyOptions failed: %v", err)
	}
	clientFiles, err := clientGen.GenerateFiles(doc, "QueryF")
	if err != nil {
		t.Fatalf("GenerateFiles client failed: %v", err)
	}
	wantClient := []string{
		"com/qq/tars/support/query/prx/EndpointF.kt",
		"com/qq/tars/support/query/prx/QueryFPrx.kt",
		"com/qq/tars/support/query/prx/QueryFPrxCallback.kt",
		"com/qq/tars/support/query/prx/QueryFPrxProxy.kt",
	}
	assertExactFileSet(t, clientFiles, wantClient)
	for _, f := range wantClient {
		if !strings.Contains(string(clientFiles[f]), "package com.qq.tars.support.query.prx\n") {
			t.Errorf("%s missing exact package override:\n%s", f, string(clientFiles[f]))
		}
	}

	// Servant mode with package_prefix via ApplyOptions
	servantGen := NewGenerator("")
	if err := servantGen.ApplyOptions(map[string]string{
		"package_prefix": "com.qq.tars.server",
		"mode":           "servant",
	}); err != nil {
		t.Fatalf("ApplyOptions servant failed: %v", err)
	}
	servantFiles, err := servantGen.GenerateFiles(doc, "QueryF")
	if err != nil {
		t.Fatalf("GenerateFiles servant failed: %v", err)
	}
	wantServant := []string{
		"com/qq/tars/server/tars/EndpointF.kt",
		"com/qq/tars/server/tars/QueryFServant.kt",
		"com/qq/tars/server/tars/QueryFServantDispatcher.kt",
	}
	assertExactFileSet(t, servantFiles, wantServant)

	// Verify Generate() writes identical bytes to GenerateFiles()
	outDir := t.TempDir()
	diskGen := NewGenerator(outDir)
	diskGen.SetPackagePrefix("com.qq.tars.server")
	diskGen.SetServantMode(true)
	if err := diskGen.Generate(doc, "QueryF"); err != nil {
		t.Fatalf("Generate to disk failed: %v", err)
	}
	for relPath, expectedBytes := range servantFiles {
		gotBytes, err := os.ReadFile(filepath.Join(outDir, filepath.FromSlash(relPath)))
		if err != nil {
			t.Fatalf("read disk file %s: %v", relPath, err)
		}
		if !bytes.Equal(gotBytes, expectedBytes) {
			t.Errorf("disk file %s differs from GenerateFiles output", relPath)
		}
	}

	// Invalid options return clear errors
	badGen := NewGenerator("")
	if err := badGen.SetMode("invalid"); err == nil {
		t.Errorf("expected error for invalid mode")
	}
	if err := badGen.ApplyOptions(map[string]string{"coroutines": "notabool"}); err == nil {
		t.Errorf("expected error for invalid coroutines boolean")
	}
	if err := badGen.ApplyOptions(map[string]string{"unknown_opt": "1"}); err == nil {
		t.Errorf("expected error for unknown option")
	}
}

func TestGenerateKotlinKeywordEscapingAndCollisions(t *testing.T) {
	idl := `
module object
{
	enum Kind
	{
		in = 0,
		is = 1,
		when = 2
	};

	const int val = 7;
	const string package = "pkg";

	struct KeywordDto
	{
		0 require int in = 1;
		1 require string is = "abc";
		2 optional bool object = true;
		3 optional long val = 10;
		4 optional float var = 1.5;
		5 optional double when = 2.5;
		6 optional string fun = "f";
		7 optional int class = 0;
		8 optional string package = "p";
		9 optional string typealias = "t";
		10 optional Kind kind = in;
	};

	key[KeywordDto, in, is];

	interface KeywordService
	{
		int when(
			int in,
			string is,
			out string object,
			string val,
			string ctx,
			string callback,
			out int ret
		);
		void onlyOut(out int ret);
	};
};
`
	doc := mustParseIDL(t, idl, "keywords.tars")

	gen := NewGenerator("")
	gen.SetPackagePrefix("com.example")
	files, err := gen.GenerateFiles(doc, "keywords")
	if err != nil {
		t.Fatalf("GenerateFiles failed: %v", err)
	}

	// Package segment `object` must be backtick-escaped in package declaration
	constCode := mustGetFile(t, files, "com/example/object/ObjectConsts.kt")
	for _, want := range []string{
		"package com.example.`object`",
		"const val `val`: Int = 7",
		`const val ` + "`package`" + `: String = "pkg"`,
	} {
		if !strings.Contains(constCode, want) {
			t.Errorf("ObjectConsts.kt missing %q\n%s", want, constCode)
		}
	}

	enumCode := mustGetFile(t, files, "com/example/object/Kind.kt")
	for _, want := range []string{
		"`in`(0),",
		"`is`(1),",
		"`when`(2);",
	} {
		if !strings.Contains(enumCode, want) {
			t.Errorf("Kind.kt missing %q\n%s", want, enumCode)
		}
	}

	dtoCode := mustGetFile(t, files, "com/example/object/KeywordDto.kt")
	for _, want := range []string{
		"package com.example.`object`",
		"var `in`: Int = 1,",
		`var ` + "`is`" + `: String = "abc",`,
		"var `object`: Boolean = true,",
		"var `val`: Long = 10L,",
		"var `var`: Float = 1.5f,",
		"var `when`: Double = 2.5,",
		`var ` + "`fun`" + `: String = "f",`,
		"var `class`: Int = 0,",
		`var ` + "`package`" + `: String = "p",`,
		`var ` + "`typealias`" + `: String = "t",`,
		"var kind: Int = Kind.`in`.value()",
		"_os.write(this.`in`, 0)",
		"this.`in` = _is.read(this.`in`, 0, true)",
		// display() must keep raw unescaped IDL field names in quotes
		`_ds.display(this.` + "`in`" + `, "in")`,
		"TarsUtil.compareTo(this.`in`, other.`in`)",
		"TarsUtil.equals(this.`is`, other.`is`)",
	} {
		if !strings.Contains(dtoCode, want) {
			t.Errorf("KeywordDto.kt missing %q\n%s", want, dtoCode)
		}
	}

	prxCode := mustGetFile(t, files, "com/example/object/KeywordServicePrx.kt")
	for _, want := range []string{
		"fun `when`(",
		`@TarsMethodParameter(name = "in") ` + "`in`: Int",
		`@TarsMethodParameter(name = "is") ` + "`is`: String",
		`@TarsHolder(name = "object") ` + "`object`: Holder<String>",
		"@TarsContext _tars_ctx: Map<String, String>?",
		"@TarsCallback _tars_callback: KeywordServicePrxCallback?",
		"suspend fun KeywordServicePrx.whenAsync(",
		"_tars_ctx: Map<String, String>? = null",
	} {
		if !strings.Contains(prxCode, want) {
			t.Errorf("KeywordServicePrx.kt missing %q\n%s", want, prxCode)
		}
	}

	cbCode := mustGetFile(t, files, "com/example/object/KeywordServicePrxCallback.kt")
	for _, want := range []string{
		"abstract fun callback_when(_tars_ret: Int, `object`: String, ret: Int)",
		"abstract fun callback_onlyOut(ret: Int)",
	} {
		if !strings.Contains(cbCode, want) {
			t.Errorf("KeywordServicePrxCallback.kt missing %q\n%s", want, cbCode)
		}
	}

	proxyCode := mustGetFile(t, files, "com/example/object/KeywordServicePrxProxy.kt")
	for _, want := range []string{
		"override fun `when`(",
		`this.invoker.invokeSync<Int>("when",`,
		// onlyOut async has 0 in-params so writer must be null
		`this.invoker.invokeAsync("onlyOut", null, _tars_cb, _tars_onSuccess, _tars_ctx)`,
	} {
		if !strings.Contains(proxyCode, want) {
			t.Errorf("KeywordServicePrxProxy.kt missing %q\n%s", want, proxyCode)
		}
	}

	dispCode := mustGetFile(t, files, "com/example/object/KeywordServiceServantDispatcher.kt")
	for _, want := range []string{
		`"when" -> {`,
		"_tars_impl.`when`(",
	} {
		if !strings.Contains(dispCode, want) {
			t.Errorf("KeywordServiceServantDispatcher.kt missing %q\n%s", want, dispCode)
		}
	}

	assertNoForbiddenRefsInMap(t, files)
}

func TestGenerateKotlinCrossNamespaceIncludesAndImportCollisions(t *testing.T) {
	tmpDir := t.TempDir()
	commonTars := `
module CommonNs
{
	enum ErrCode
	{
		OK = 0,
		FAIL = 1
	};

	struct SharedDto
	{
		0 require int code;
		1 optional string info = "";
	};

	struct Header
	{
		0 require string traceId;
	};
};
`
	if err := os.WriteFile(filepath.Join(tmpDir, "Common.tars"), []byte(commonTars), 0644); err != nil {
		t.Fatalf("write Common.tars: %v", err)
	}

	svcTars := `
#include "Common.tars"
module SvcNs
{
	struct Header
	{
		0 require int localVersion;
	};

	struct Wrapper
	{
		0 require CommonNs::SharedDto dto;
		1 optional CommonNs::ErrCode err = CommonNs::FAIL;
		2 optional CommonNs::Header remoteHeader;
		3 require Header localHeader;
		4 optional vector<CommonNs::SharedDto> dtoList;
		5 optional map<string, CommonNs::SharedDto> dtoMap;
	};

	interface BridgeService
	{
		CommonNs::ErrCode forward(
			CommonNs::SharedDto req,
			CommonNs::Header hdr,
			out CommonNs::SharedDto rsp
		);
	};
};
`
	svcPath := filepath.Join(tmpDir, "Service.tars")
	if err := os.WriteFile(svcPath, []byte(svcTars), 0644); err != nil {
		t.Fatalf("write Service.tars: %v", err)
	}

	p := parser.NewParser(svcTars, svcPath, []string{tmpDir})
	doc, err := p.Parse()
	if err != nil {
		t.Fatalf("parse Service.tars failed: %v", err)
	}

	gen := NewGenerator("")
	gen.SetPackagePrefix("com.example.")
	files, err := gen.GenerateFiles(doc, "Service")
	if err != nil {
		t.Fatalf("GenerateFiles failed: %v", err)
	}

	wrapperCode := mustGetFile(t, files, "com/example/svcns/Wrapper.kt")
	for _, want := range []string{
		"package com.example.svcns",
		// Unambiguous cross-namespace types get clean imports
		"import com.example.commonns.ErrCode",
		"import com.example.commonns.SharedDto",
		"var dto: SharedDto = SharedDto(),",
		"var err: Int = ErrCode.FAIL.value(),",
		// Colliding Header keeps local unqualified and qualifies CommonNs::Header
		"var remoteHeader: com.example.commonns.Header? = null,",
		"var localHeader: Header = Header(),",
		"var dtoList: MutableList<SharedDto> = mutableListOf(),",
		"var dtoMap: MutableMap<String, SharedDto> = mutableMapOf()",
	} {
		if !strings.Contains(wrapperCode, want) {
			t.Errorf("Wrapper.kt missing %q\n%s", want, wrapperCode)
		}
	}
	if strings.Contains(wrapperCode, "import com.example.commonns.Header") {
		t.Errorf("Wrapper.kt must NOT import colliding com.example.commonns.Header:\n%s", wrapperCode)
	}

	// Verify RPC files resolve cross-namespace enum -> Int and structs cleanly
	dispCode := mustGetFile(t, files, "com/example/svcns/BridgeServiceServantDispatcher.kt")
	for _, want := range []string{
		"import com.example.commonns.SharedDto",
		"val _tars_p1: SharedDto = ((_tars_is.read(_tars_cache_0_p1, 1, false) as? SharedDto) ?: SharedDto())",
		"val _tars_p2: com.example.commonns.Header = ((_tars_is.read(_tars_cache_0_p2, 2, false) as? com.example.commonns.Header) ?: com.example.commonns.Header())",
		"val _tars_p3: Holder<SharedDto> = Holder(((_tars_is.read(_tars_cache_0_p3, 3, false) as? SharedDto) ?: SharedDto()))",
		"val _tars_ret: Int = _tars_impl.forward(_tars_p1, _tars_p2, _tars_p3)",
	} {
		if !strings.Contains(dispCode, want) {
			t.Errorf("BridgeServiceServantDispatcher.kt missing %q\n%s", want, dispCode)
		}
	}

	// Verify package override only applies to primary namespace, not included CommonNs
	overrideGen := NewGenerator("")
	overrideGen.SetPackagePrefix("com.example.")
	overrideGen.SetPackageName("com.custom.svc")
	overrideFiles, err := overrideGen.GenerateFiles(doc, "Service")
	if err != nil {
		t.Fatalf("GenerateFiles with package override failed: %v", err)
	}
	overrideWrapper := mustGetFile(t, overrideFiles, "com/custom/svc/Wrapper.kt")
	for _, want := range []string{
		"package com.custom.svc",
		"import com.example.commonns.SharedDto",
		"com.example.commonns.Header",
	} {
		if !strings.Contains(overrideWrapper, want) {
			t.Errorf("Wrapper.kt (override) missing %q\n%s", want, overrideWrapper)
		}
	}
}

func TestGenerateKotlinKDocAndDeterministicOutput(t *testing.T) {
	// Test KDoc formatting helper directly (including LeadingComments/TrailingComments struct metadata)
	type annotatedNode struct {
		LeadingComments  string
		TrailingComments string
	}
	var sb strings.Builder
	emitKDoc(&sb, "    ", &annotatedNode{
		LeadingComments:  "/** Line one\n * Line two with */ danger */",
		TrailingComments: "// Trailing note",
	}, "fallback")
	kdoc := sb.String()
	for _, want := range []string{
		"    /**\n",
		"     * Line one\n",
		"     * Line two with * / danger\n",
		"     * Trailing note\n",
		"     */\n",
	} {
		if !strings.Contains(kdoc, want) {
			t.Errorf("emitKDoc missing %q\n%s", want, kdoc)
		}
	}

	// Verify nested block-comment delimiters and boundary combinations (/*/, */*, /*/*)
	// plus bare CR cannot produce raw /* or */ inside KDoc body lines.
	var nestedSB strings.Builder
	emitKDoc(&nestedSB, "", &annotatedNode{
		LeadingComments:  "open /* close */ combo /*/ reverse */* double /*/*\rbare cr",
		TrailingComments: "tail /* note",
	}, "")
	nested := nestedSB.String()
	lines := strings.Split(strings.TrimSpace(nested), "\n")
	if len(lines) < 4 || lines[0] != "/**" || lines[len(lines)-1] != " */" {
		t.Fatalf("unexpected KDoc wrapper:\n%s", nested)
	}
	for _, bodyLine := range lines[1 : len(lines)-1] {
		if strings.Contains(bodyLine, "/*") || strings.Contains(bodyLine, "*/") {
			t.Errorf("KDoc body line still contains raw block-comment delimiter: %q", bodyLine)
		}
		if strings.Contains(bodyLine, "\r") {
			t.Errorf("KDoc body line still contains bare CR: %q", bodyLine)
		}
	}

	// Test deterministic output across repeated GenerateFiles invocations
	idl := `
module DetApp
{
	enum Code { A = 0, B = 1 };
	const int C1 = 1;
	const string C2 = "two";
	struct S1 {
		0 require int id;
		1 optional map<string, vector<int>> m;
	};
	struct S2 {
		0 require S1 s1;
		1 optional Code code = B;
	};
	interface Svc {
		S2 call(S1 req, out map<int, S1> outMap);
	};
};
`
	doc := mustParseIDL(t, idl, "det.tars")
	gen := NewGenerator("")
	gen.SetPackagePrefix("com.det.")

	baseline, err := gen.GenerateFiles(doc, "det")
	if err != nil {
		t.Fatalf("baseline GenerateFiles failed: %v", err)
	}

	for iter := 0; iter < 10; iter++ {
		got, err := gen.GenerateFiles(doc, "det")
		if err != nil {
			t.Fatalf("iter %d GenerateFiles failed: %v", iter, err)
		}
		if len(got) != len(baseline) {
			t.Fatalf("iter %d file count mismatch: %d vs %d", iter, len(got), len(baseline))
		}
		for path, wantBytes := range baseline {
			gotBytes, ok := got[path]
			if !ok {
				t.Fatalf("iter %d missing file %s", iter, path)
			}
			if !bytes.Equal(gotBytes, wantBytes) {
				t.Fatalf("iter %d non-deterministic output in %s", iter, path)
			}
		}
	}

	// Empty enum edge case (synthetic AST)
	emptyEnumDoc := &ast.Document{
		Namespaces: []*ast.Namespace{
			{
				Name:  "EdgeNs",
				Enums: []*ast.Enum{{Name: "EmptyEnum"}},
			},
		},
	}
	edgeFiles, err := gen.GenerateFiles(emptyEnumDoc, "edge")
	if err != nil {
		t.Fatalf("GenerateFiles empty enum failed: %v", err)
	}
	emptyEnumCode := mustGetFile(t, edgeFiles, "com/det/edgens/EmptyEnum.kt")
	if !strings.Contains(emptyEnumCode, "enum class EmptyEnum(private val value: Int) {\n    ;\n") {
		t.Errorf("EmptyEnum.kt invalid empty enum syntax:\n%s", emptyEnumCode)
	}
}

func mustParseIDL(t *testing.T, idl, filename string) *ast.Document {
	t.Helper()
	p := parser.NewParser(idl, filename, nil)
	doc, err := p.ParseString(idl)
	if err != nil {
		t.Fatalf("parse %s failed: %v", filename, err)
	}
	return doc
}

func mustGetFile(t *testing.T, files map[string][]byte, relPath string) string {
	t.Helper()
	b, ok := files[relPath]
	if !ok {
		keys := make([]string, 0, len(files))
		for k := range files {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		t.Fatalf("expected generated file %q; got %v", relPath, keys)
	}
	return string(b)
}

func mustReadFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(b)
}

func assertExactFileSet(t *testing.T, files map[string][]byte, want []string) {
	t.Helper()
	got := make([]string, 0, len(files))
	for k := range files {
		got = append(got, k)
	}
	sort.Strings(got)
	wantSorted := append([]string(nil), want...)
	sort.Strings(wantSorted)
	if len(got) != len(wantSorted) {
		t.Fatalf("file set mismatch:\n got: %v\nwant: %v", got, wantSorted)
	}
	for i := range got {
		if got[i] != wantSorted[i] {
			t.Fatalf("file set mismatch:\n got: %v\nwant: %v", got, wantSorted)
		}
	}
}

func assertNoForbiddenRefsInMap(t *testing.T, files map[string][]byte) {
	t.Helper()
	for name, b := range files {
		assertNoForbiddenRefsInCode(t, name, string(b))
	}
}

func assertNoForbiddenRefsInDir(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read dir %s: %v", dir, err)
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".kt") {
			continue
		}
		assertNoForbiddenRefsInCode(t, e.Name(), mustReadFile(t, filepath.Join(dir, e.Name())))
	}
}

func assertNoForbiddenRefsInCode(t *testing.T, name, code string) {
	t.Helper()
	forbidden := []string{
		"java.lang.reflect",
		"java.lang.invoke",
		"kotlin.reflect",
		"Proxy.newProxyInstance",
		"MethodHandles",
		"AnalystManager",
		"com.qq.tars.rpc.netty",
		"com.qq.tars.server.",
		"com.qq.tars.client.rpc",
	}
	for _, bad := range forbidden {
		if strings.Contains(code, bad) {
			t.Errorf("%s contains forbidden reflection/runtime reference %q", name, bad)
		}
	}
}

func TestBooleanStructAndOptionalScalars(t *testing.T) {
	const idl = `module Conformance {
  struct Boolean {
   0 require bool data;
   1 optional int count = 5;
   2 optional string label = "a";
  };
 };`
	gen := NewGenerator("")
	files, err := gen.GenerateFiles(mustParseIDL(t, idl, "booleans.tars"), "booleans")
	if err != nil {
		t.Fatal(err)
	}
	code := mustGetFile(t, files, "conformance/Boolean.kt")
	for _, want := range []string{
		"var data: kotlin.Boolean = false",
		"override fun equals(other: Any?): kotlin.Boolean",
		"if (this.count != 5) _os.write(this.count, 1)",
		"this.count = _is.read(5, 1, false)",
		`if (this.label != "a") _os.write(this.label, 2)`,
		`this.label = _is.read("a", 2, false)`,
	} {
		if !strings.Contains(code, want) {
			t.Errorf("missing %q", want)
		}
	}
}

func TestDefaultConstructorSlotLimit(t *testing.T) {
	// 124 wide primitives, four masks, receiver and marker use 254 slots.
	for _, tc := range []struct {
		extra string
		data  bool
	}{
		{"124 require int last;", true},
		{"124 require double last;", false},
	} {
		var fields strings.Builder
		for i := 0; i < 124; i++ {
			fmt.Fprintf(&fields, "%d require long p%d;", i, i)
		}
		idl := "module Demo { struct Wide {" + fields.String() + tc.extra + "};};"
		files, err := NewGenerator("").GenerateFiles(mustParseIDL(t, idl, "wide.tars"), "wide")
		if err != nil {
			t.Fatal(err)
		}
		code := mustGetFile(t, files, "demo/Wide.kt")
		if strings.Contains(code, "data class Wide") != tc.data || !strings.Contains(code, "var last:") {
			t.Fatalf("incorrect constructor for %s", tc.extra)
		}
	}
}
