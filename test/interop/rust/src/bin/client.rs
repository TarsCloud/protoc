use std::collections::HashMap;
use std::process::ExitCode;

use tars_complex_interop_rust::common::interop_common::{
    CommonMeta, CommonResult, CommonStatus, COMMON_NAMESPACE_TAG, COMMON_PROTOCOL_VERSION,
};
use tars_complex_interop_rust::complex::interop_test::{
    ComplexServiceProxy, LeafDetail, MiddleRecord, RootEnvelope, StatusCode,
    COMPLEX_SCHEMA_VERSION, COMPLEX_SERVICE_NAME, MAX_BATCH_WEIGHT,
};
use tars_complex_interop_rust::{
    build_computed_outputs, build_leaf_a, build_leaf_b, build_meta_a, build_meta_b, SERVANT_OBJ,
};
use tars_core::Context;
use tars_rpc::Communicator;

type CheckResult = std::result::Result<(), String>;

fn check_eq<T: PartialEq + std::fmt::Debug>(label: &str, actual: &T, expected: &T) -> CheckResult {
    if actual != expected {
        return Err(format!(
            "{} mismatch: got {:?}, expected {:?}",
            label, actual, expected
        ));
    }
    Ok(())
}

fn check_f32_eq(label: &str, actual: f32, expected: f32) -> CheckResult {
    if (actual - expected).abs() > 1e-6 || actual.is_nan() {
        return Err(format!(
            "{} mismatch: got {}, expected {} (tol 1e-6)",
            label, actual, expected
        ));
    }
    Ok(())
}

fn check_f64_eq(label: &str, actual: f64, expected: f64) -> CheckResult {
    if (actual - expected).abs() > 1e-9 || actual.is_nan() {
        return Err(format!(
            "{} mismatch: got {}, expected {} (tol 1e-9)",
            label, actual, expected
        ));
    }
    Ok(())
}

fn check_leaf_eq(prefix: &str, actual: &LeafDetail, expected: &LeafDetail) -> CheckResult {
    check_eq(&format!("{}.flag", prefix), &actual.flag, &expected.flag)?;
    check_eq(&format!("{}.b_val", prefix), &actual.b_val, &expected.b_val)?;
    check_eq(&format!("{}.ub_val", prefix), &actual.ub_val, &expected.ub_val)?;
    check_eq(&format!("{}.s_val", prefix), &actual.s_val, &expected.s_val)?;
    check_eq(&format!("{}.us_val", prefix), &actual.us_val, &expected.us_val)?;
    check_eq(&format!("{}.i_val", prefix), &actual.i_val, &expected.i_val)?;
    check_eq(&format!("{}.ui_val", prefix), &actual.ui_val, &expected.ui_val)?;
    check_eq(&format!("{}.l_val", prefix), &actual.l_val, &expected.l_val)?;
    check_f32_eq(&format!("{}.f_val", prefix), actual.f_val, expected.f_val)?;
    check_f64_eq(&format!("{}.d_val", prefix), actual.d_val, expected.d_val)?;
    check_eq(&format!("{}.str_val", prefix), &actual.str_val, &expected.str_val)?;
    check_eq(
        &format!("{}.binary_payload", prefix),
        &actual.binary_payload,
        &expected.binary_payload,
    )?;
    check_eq(
        &format!("{}.opt_bool", prefix),
        &actual.opt_bool,
        &expected.opt_bool,
    )?;
    check_eq(
        &format!("{}.opt_neg_int", prefix),
        &actual.opt_neg_int,
        &expected.opt_neg_int,
    )?;
    check_f32_eq(
        &format!("{}.opt_float", prefix),
        actual.opt_float,
        expected.opt_float,
    )?;
    check_eq(
        &format!("{}.opt_str", prefix),
        &actual.opt_str,
        &expected.opt_str,
    )?;
    check_eq(
        &format!("{}.opt_status", prefix),
        &actual.opt_status,
        &expected.opt_status,
    )?;
    Ok(())
}

fn check_common_meta_eq(prefix: &str, actual: &CommonMeta, expected: &CommonMeta) -> CheckResult {
    check_eq(&format!("{}.trace_id", prefix), &actual.trace_id, &expected.trace_id)?;
    check_eq(
        &format!("{}.source_lang", prefix),
        &actual.source_lang,
        &expected.source_lang,
    )?;
    check_eq(
        &format!("{}.timestamp_ms", prefix),
        &actual.timestamp_ms,
        &expected.timestamp_ms,
    )?;
    check_eq(&format!("{}.status", prefix), &actual.status, &expected.status)?;
    check_eq(&format!("{}.priority", prefix), &actual.priority, &expected.priority)?;
    check_eq(&format!("{}.headers", prefix), &actual.headers, &expected.headers)?;
    Ok(())
}

fn check_common_result_eq(
    prefix: &str,
    actual: &CommonResult,
    expected: &CommonResult,
) -> CheckResult {
    check_eq(&format!("{}.status", prefix), &actual.status, &expected.status)?;
    check_eq(
        &format!("{}.processed_count", prefix),
        &actual.processed_count,
        &expected.processed_count,
    )?;
    check_eq(
        &format!("{}.total_score", prefix),
        &actual.total_score,
        &expected.total_score,
    )?;
    check_eq(&format!("{}.summary", prefix), &actual.summary, &expected.summary)?;
    check_eq(
        &format!("{}.trace_ids", prefix),
        &actual.trace_ids,
        &expected.trace_ids,
    )?;
    check_eq(
        &format!("{}.lang_counts", prefix),
        &actual.lang_counts,
        &expected.lang_counts,
    )?;
    Ok(())
}

/// Explicitly compares all 8 fields of `MiddleRecord` (never relying on keyed `PartialEq`).
fn check_middle_record_eq(
    prefix: &str,
    actual: &MiddleRecord,
    expected: &MiddleRecord,
) -> CheckResult {
    check_eq(
        &format!("{}.record_id", prefix),
        &actual.record_id,
        &expected.record_id,
    )?;
    check_eq(
        &format!("{}.category", prefix),
        &actual.category,
        &expected.category,
    )?;
    check_eq(&format!("{}.status", prefix), &actual.status, &expected.status)?;
    check_common_meta_eq(
        &format!("{}.common_meta", prefix),
        &actual.common_meta,
        &expected.common_meta,
    )?;
    check_leaf_eq(
        &format!("{}.primary_leaf", prefix),
        &actual.primary_leaf,
        &expected.primary_leaf,
    )?;
    check_eq(
        &format!("{}.extra_leaves.len", prefix),
        &actual.extra_leaves.len(),
        &expected.extra_leaves.len(),
    )?;
    for (i, (a, e)) in actual
        .extra_leaves
        .iter()
        .zip(expected.extra_leaves.iter())
        .enumerate()
    {
        check_leaf_eq(&format!("{}.extra_leaves[{}]", prefix, i), a, e)?;
    }
    check_eq(
        &format!("{}.named_leaves.len", prefix),
        &actual.named_leaves.len(),
        &expected.named_leaves.len(),
    )?;
    for (k, exp_leaf) in &expected.named_leaves {
        let act_leaf = actual
            .named_leaves
            .get(k)
            .ok_or_else(|| format!("{}.named_leaves missing key {:?}", prefix, k))?;
        check_leaf_eq(&format!("{}.named_leaves[{:?}]", prefix, k), act_leaf, exp_leaf)?;
    }
    check_eq(
        &format!("{}.grouped_labels", prefix),
        &actual.grouped_labels,
        &expected.grouped_labels,
    )?;
    Ok(())
}

/// Explicitly compares all 8 fields of `RootEnvelope` recursively.
fn check_root_envelope_eq(
    prefix: &str,
    actual: &RootEnvelope,
    expected: &RootEnvelope,
) -> CheckResult {
    check_eq(
        &format!("{}.envelope_id", prefix),
        &actual.envelope_id,
        &expected.envelope_id,
    )?;
    check_eq(
        &format!("{}.schema_version", prefix),
        &actual.schema_version,
        &expected.schema_version,
    )?;
    check_middle_record_eq(
        &format!("{}.primary_record", prefix),
        &actual.primary_record,
        &expected.primary_record,
    )?;
    check_eq(
        &format!("{}.history_records.len", prefix),
        &actual.history_records.len(),
        &expected.history_records.len(),
    )?;
    for (i, (a, e)) in actual
        .history_records
        .iter()
        .zip(expected.history_records.iter())
        .enumerate()
    {
        check_middle_record_eq(&format!("{}.history_records[{}]", prefix, i), a, e)?;
    }
    check_eq(
        &format!("{}.record_index.len", prefix),
        &actual.record_index.len(),
        &expected.record_index.len(),
    )?;
    for (k, exp_rec) in &expected.record_index {
        let act_rec = actual
            .record_index
            .get(k)
            .ok_or_else(|| format!("{}.record_index missing key {:?}", prefix, k))?;
        check_middle_record_eq(&format!("{}.record_index[{:?}]", prefix, k), act_rec, exp_rec)?;
    }
    check_common_meta_eq(
        &format!("{}.envelope_meta", prefix),
        &actual.envelope_meta,
        &expected.envelope_meta,
    )?;
    check_eq(&format!("{}.tags", prefix), &actual.tags, &expected.tags)?;
    check_eq(&format!("{}.note", prefix), &actual.note, &expected.note)?;
    Ok(())
}

fn parse_target() -> std::result::Result<(String, String), String> {
    let args: Vec<String> = std::env::args().skip(1).collect();
    match args.len() {
        0 => Ok(("127.0.0.1".to_string(), "19103".to_string())),
        1 => {
            let (h, p) = args[0]
                .rsplit_once(':')
                .ok_or_else(|| format!("expected <host:port> or <host> <port>, got {:?}", args[0]))?;
            Ok((h.to_string(), p.to_string()))
        }
        _ => Ok((args[0].clone(), args[1].clone())),
    }
}

async fn run_suite(host: &str, port: &str) -> CheckResult {
    let obj_name = format!("{}@tcp -h {} -p {} -t 10000", SERVANT_OBJ, host, port);
    let comm = Communicator::new();
    let proxy = comm
        .string_to_proxy(&obj_name)
        .map_err(|e| format!("string_to_proxy failed: {}", e))?;
    let client = ComplexServiceProxy::new(proxy);
    #[cfg(feature = "push")]
    if std::env::var("RPC_PUSH").as_deref() == Ok("1") {
        use tars_complex_interop_rust::complex::interop_test::PushNotice;
        let (tx, mut rx) = tokio::sync::mpsc::channel(2);
        client.set_typed_push_callback::<PushNotice, _>(move |notice| {
            let _ = tx.try_send(notice);
        });
        let mut probe = build_leaf_a();
        probe.i_val = 42;
        probe.str_val = "interop-push-probe".into();
        let expected = probe.i_val;
        let (code, _) = client.echo_scalars(Context::new(), probe).await.map_err(|e| e.to_string())?;
        check_eq("probe", &code, &expected)?;
        let notice = tokio::time::timeout(std::time::Duration::from_secs(3), rx.recv())
            .await.map_err(|_| "missing push")?.ok_or("push closed")?;
        let notice = notice.map_err(|e| e.to_string())?;
        check_eq("push.seq", &notice.seq, &42)?;
        check_eq("push.text", &notice.text.as_str(), &"push")?;
        println!("RPC_PUSH_OK");
    }


    let leaf_a = build_leaf_a();
    let leaf_b = build_leaf_b();
    let meta_a = build_meta_a();
    let meta_b = build_meta_b();

    // 0. tars_ping
    {
        let resp = client
            .proxy()
            .invoke(
                Context::new(),
                "tars_ping",
                Vec::new(),
                HashMap::new(),
                HashMap::new(),
            )
            .await
            .map_err(|e| format!("[0] tars_ping RPC error: {}", e))?;
        check_eq("[0] tars_ping.i_ret", &resp.i_ret, &0)?;
        println!("[PASS] 0. tars_ping");
    }

    // 1. echoScalars
    {
        let (ret, rsp) = client
            .echo_scalars(Context::new(), leaf_a.clone())
            .await
            .map_err(|e| format!("[1] echoScalars RPC error: {}", e))?;
        check_eq("[1] echoScalars.ret", &ret, &-987654321)?;
        let mut expected = leaf_a.clone();
        expected.i_val = -987654320;
        expected.ui_val = 3_000_000_001;
        expected.str_val = "echo:hello-tars-跨语言-🚀".to_string();
        check_leaf_eq("[1] echoScalars.rsp", &rsp, &expected)?;
        println!("[PASS] 1. echoScalars");
    }

    // 2. handleEnumAndConst
    {
        check_eq("const COMPLEX_SCHEMA_VERSION", &COMPLEX_SCHEMA_VERSION, &3)?;
        check_eq("const MAX_BATCH_WEIGHT", &MAX_BATCH_WEIGHT, &1_000_000)?;
        check_eq(
            "const COMPLEX_SERVICE_NAME",
            &COMPLEX_SERVICE_NAME,
            &"ComplexInteropService",
        )?;
        check_eq("const COMMON_PROTOCOL_VERSION", &COMMON_PROTOCOL_VERSION, &1)?;
        check_eq(
            "const COMMON_NAMESPACE_TAG",
            &COMMON_NAMESPACE_TAG,
            &"interop-common-v1",
        )?;

        // 2a
        let (ret, next_status, schema_ver, svc_name) = client
            .handle_enum_and_const(Context::new(), StatusCode::STATUS_PENDING, 1)
            .await
            .map_err(|e| format!("[2a] handleEnumAndConst RPC error: {}", e))?;
        check_eq("[2a] ret", &ret, &StatusCode::STATUS_DEGRADED)?;
        check_eq("[2a] next_status", &next_status, &StatusCode::STATUS_DEGRADED)?;
        check_eq("[2a] schema_version", &schema_ver, &3)?;
        check_eq(
            "[2a] service_name",
            &svc_name,
            &"ComplexInteropService".to_string(),
        )?;

        // 2b
        let (ret, next_status, schema_ver, svc_name) = client
            .handle_enum_and_const(Context::new(), StatusCode::STATUS_FAILED, 0)
            .await
            .map_err(|e| format!("[2b] handleEnumAndConst RPC error: {}", e))?;
        check_eq("[2b] ret", &ret, &StatusCode::STATUS_FAILED)?;
        check_eq("[2b] next_status", &next_status, &StatusCode::STATUS_ARCHIVED)?;
        check_eq("[2b] schema_version", &schema_ver, &3)?;
        check_eq(
            "[2b] service_name",
            &svc_name,
            &"ComplexInteropService".to_string(),
        )?;
        println!("[PASS] 2. handleEnumAndConst (2a, 2b)");
    }

    // 3. processBinaryAndVectors
    {
        let raw_bytes = vec![0x00, 0x11, 0x7f, 0x80, 0xfe, 0xff];
        let numbers = vec![-100, 0, 7, 50000];
        let texts = vec!["alpha".to_string(), "".to_string(), "中文-γ".to_string()];
        let leaves = vec![leaf_a.clone(), leaf_b.clone()];

        let (ret, reversed_bytes, doubled_numbers, tagged_texts, out_leaves) = client
            .process_binary_and_vectors(
                Context::new(),
                raw_bytes,
                numbers,
                texts,
                leaves.clone(),
            )
            .await
            .map_err(|e| format!("[3] processBinaryAndVectors RPC error: {}", e))?;

        check_eq("[3] ret", &ret, &15)?;
        check_eq(
            "[3] reversed_bytes",
            &reversed_bytes,
            &vec![0xff, 0xfe, 0x80, 0x7f, 0x11, 0x00],
        )?;
        check_eq(
            "[3] doubled_numbers",
            &doubled_numbers,
            &vec![-200, 0, 14, 100000],
        )?;
        check_eq(
            "[3] tagged_texts",
            &tagged_texts,
            &vec![
                "v:alpha".to_string(),
                "v:".to_string(),
                "v:中文-γ".to_string(),
            ],
        )?;
        check_eq("[3] out_leaves.len", &out_leaves.len(), &2)?;
        check_leaf_eq("[3] out_leaves[0]", &out_leaves[0], &leaf_a)?;
        check_leaf_eq("[3] out_leaves[1]", &out_leaves[1], &leaf_b)?;
        println!("[PASS] 3. processBinaryAndVectors");
    }

    // 4. transformNestedMaps
    {
        let mut str_map = HashMap::new();
        str_map.insert("env".to_string(), "interop".to_string());
        str_map.insert("empty".to_string(), "".to_string());
        str_map.insert("lang".to_string(), "4x4".to_string());

        let mut grouped_map = HashMap::new();
        grouped_map.insert(1, vec!["a".to_string(), "b".to_string()]);
        grouped_map.insert(2, vec!["".to_string(), "中文".to_string()]);
        grouped_map.insert(99, vec!["z".to_string()]);

        let mut leaf_map = HashMap::new();
        leaf_map.insert("k1".to_string(), leaf_a.clone());
        leaf_map.insert("k2".to_string(), leaf_b.clone());

        let (ret, out_str_map, out_grouped_map, out_leaf_map) = client
            .transform_nested_maps(
                Context::new(),
                str_map.clone(),
                grouped_map.clone(),
                leaf_map,
            )
            .await
            .map_err(|e| format!("[4] transformNestedMaps RPC error: {}", e))?;

        check_eq("[4] ret", &ret, &8)?;
        let mut expected_str_map = str_map;
        expected_str_map.insert("server_echo".to_string(), "ok".to_string());
        check_eq("[4] out_str_map", &out_str_map, &expected_str_map)?;
        check_eq("[4] out_grouped_map", &out_grouped_map, &grouped_map)?;
        check_eq("[4] out_leaf_map.len", &out_leaf_map.len(), &2)?;
        let k1 = out_leaf_map
            .get("k1")
            .ok_or_else(|| "[4] out_leaf_map missing key \"k1\"".to_string())?;
        let k2 = out_leaf_map
            .get("k2")
            .ok_or_else(|| "[4] out_leaf_map missing key \"k2\"".to_string())?;
        check_leaf_eq("[4] out_leaf_map[\"k1\"]", k1, &leaf_a)?;
        check_leaf_eq("[4] out_leaf_map[\"k2\"]", k2, &leaf_b)?;
        println!("[PASS] 4. transformNestedMaps");
    }

    // 5. processDeepStruct
    {
        let mut primary_named = HashMap::new();
        primary_named.insert("n1".to_string(), leaf_a.clone());
        primary_named.insert("n2".to_string(), leaf_b.clone());
        let mut primary_grouped = HashMap::new();
        primary_grouped.insert(10, vec!["p1".to_string(), "p2".to_string()]);
        primary_grouped.insert(20, vec!["p3".to_string()]);

        let mid_primary = MiddleRecord {
            record_id: 1001,
            category: "primary".to_string(),
            status: StatusCode::STATUS_PENDING,
            common_meta: meta_a.clone(),
            primary_leaf: leaf_a.clone(),
            extra_leaves: vec![leaf_b.clone()],
            named_leaves: primary_named,
            grouped_labels: primary_grouped,
        };

        let mut hist_named = HashMap::new();
        hist_named.insert("h1".to_string(), leaf_b.clone());
        let mut hist_grouped = HashMap::new();
        hist_grouped.insert(1, vec!["hist".to_string()]);

        let mid_hist = MiddleRecord {
            record_id: 1002,
            category: "history".to_string(),
            status: StatusCode::STATUS_ARCHIVED,
            common_meta: meta_b.clone(),
            primary_leaf: leaf_b.clone(),
            extra_leaves: vec![leaf_a.clone()],
            named_leaves: hist_named,
            grouped_labels: hist_grouped,
        };

        let mut idx_named = HashMap::new();
        idx_named.insert("i1".to_string(), leaf_b.clone());
        let mut idx_grouped = HashMap::new();
        idx_grouped.insert(7, vec!["idx".to_string(), "七".to_string()]);

        let mid_indexed = MiddleRecord {
            record_id: 1003,
            category: "index".to_string(),
            status: StatusCode::STATUS_DEGRADED,
            common_meta: meta_a.clone(),
            primary_leaf: leaf_a.clone(),
            extra_leaves: vec![],
            named_leaves: idx_named,
            grouped_labels: idx_grouped,
        };

        let mut record_index = HashMap::new();
        record_index.insert("idx-1".to_string(), mid_indexed);

        let req = RootEnvelope {
            envelope_id: "env-deep-01".to_string(),
            schema_version: COMPLEX_SCHEMA_VERSION,
            primary_record: mid_primary,
            history_records: vec![mid_hist],
            record_index,
            envelope_meta: meta_a.clone(),
            tags: vec!["init".to_string(), "v3".to_string()],
            note: "client-note".to_string(),
        };

        let (rsp, total_leaf_count) = client
            .process_deep_struct(Context::new(), req.clone(), "srv-checked".to_string())
            .await
            .map_err(|e| format!("[5] processDeepStruct RPC error: {}", e))?;

        check_eq("[5] total_leaf_count", &total_leaf_count, &9)?;

        let mut expected = req;
        expected.note = "client-note|srv-checked".to_string();
        expected.tags.push("srv-checked".to_string());
        expected.primary_record.status = StatusCode::STATUS_ACTIVE;
        check_root_envelope_eq("[5] rsp", &rsp, &expected)?;
        println!("[PASS] 5. processDeepStruct");
    }

    // 6. computeWithOutParams
    {
        let (ret, sum_out, sequence_out, middle_out, root_out) = client
            .compute_with_out_params(Context::new(), 17, 5_000_000_000, "calc".to_string())
            .await
            .map_err(|e| format!("[6] computeWithOutParams RPC error: {}", e))?;

        let (exp_ret, exp_sum, exp_seq, exp_mid, exp_root) =
            build_computed_outputs(17, 5_000_000_000, "calc");
        check_eq("[6] ret", &ret, &exp_ret)?;
        check_eq("[6] ret literal", &ret, &"calc=5000000017".to_string())?;
        check_eq("[6] sum_out", &sum_out, &exp_sum)?;
        check_eq("[6] sequence_out", &sequence_out, &exp_seq)?;
        check_middle_record_eq("[6] middle_out", &middle_out, &exp_mid)?;
        check_root_envelope_eq("[6] root_out", &root_out, &exp_root)?;
        println!("[PASS] 6. computeWithOutParams");
    }

    // 7. voidWithOutOnly
    {
        let (result_text, checksum_bytes) = client
            .void_with_out_only(Context::new(), "ping".to_string(), 3)
            .await
            .map_err(|e| format!("[7] voidWithOutOnly RPC error: {}", e))?;

        check_eq("[7] result_text", &result_text, &"ping-ping-ping".to_string())?;
        check_eq(
            "[7] checksum_bytes",
            &checksum_bytes,
            &vec![0x00, 0x03, 0x7f, 0x80, 0xff],
        )?;
        println!("[PASS] 7. voidWithOutOnly");
    }

    // 8. checkOptionalDefaults (8a, 8b, 8c)
    {
        // 8a: Omitted / Default values (only required fields 0..10 set)
        let mut probe = LeafDetail::default();
        probe.flag = false;
        probe.b_val = 1;
        probe.ub_val = 2;
        probe.s_val = 3;
        probe.us_val = 4;
        probe.i_val = 303;
        probe.ui_val = 5;
        probe.l_val = 6;
        probe.f_val = 0.5;
        probe.d_val = 1.25;
        probe.str_val = "req-only".to_string();

        let (ret, seen_bool, seen_neg_int, seen_float, seen_str, seen_status) = client
            .check_optional_defaults(Context::new(), probe.clone())
            .await
            .map_err(|e| format!("[8a] checkOptionalDefaults RPC error: {}", e))?;
        check_eq("[8a] ret", &ret, &303)?;
        check_eq("[8a] seen_opt_bool", &seen_bool, &true)?;
        check_eq("[8a] seen_opt_neg_int", &seen_neg_int, &-42)?;
        check_f32_eq("[8a] seen_opt_float", seen_float, 2.5)?;
        check_eq("[8a] seen_opt_str", &seen_str, &"default-leaf".to_string())?;
        check_eq("[8a] seen_opt_status", &seen_status, &StatusCode::STATUS_PENDING)?;

        // 8b: Explicit zero / false / empty overrides
        probe.opt_bool = false;
        probe.opt_neg_int = 0;
        probe.opt_float = 0.0;
        probe.opt_str = String::new();
        probe.opt_status = StatusCode::STATUS_UNKNOWN;

        let (ret, seen_bool, seen_neg_int, seen_float, seen_str, seen_status) = client
            .check_optional_defaults(Context::new(), probe.clone())
            .await
            .map_err(|e| format!("[8b] checkOptionalDefaults RPC error: {}", e))?;
        check_eq("[8b] ret", &ret, &303)?;
        check_eq("[8b] seen_opt_bool", &seen_bool, &false)?;
        check_eq("[8b] seen_opt_neg_int", &seen_neg_int, &0)?;
        check_f32_eq("[8b] seen_opt_float", seen_float, 0.0)?;
        check_eq("[8b] seen_opt_str", &seen_str, &String::new())?;
        check_eq("[8b] seen_opt_status", &seen_status, &StatusCode::STATUS_UNKNOWN)?;

        // 8c: Explicit custom non-default values
        probe.opt_bool = false;
        probe.opt_neg_int = 999;
        probe.opt_float = -7.25;
        probe.opt_str = "custom-opt".to_string();
        probe.opt_status = StatusCode::STATUS_DEGRADED;

        let (ret, seen_bool, seen_neg_int, seen_float, seen_str, seen_status) = client
            .check_optional_defaults(Context::new(), probe)
            .await
            .map_err(|e| format!("[8c] checkOptionalDefaults RPC error: {}", e))?;
        check_eq("[8c] ret", &ret, &303)?;
        check_eq("[8c] seen_opt_bool", &seen_bool, &false)?;
        check_eq("[8c] seen_opt_neg_int", &seen_neg_int, &999)?;
        check_f32_eq("[8c] seen_opt_float", seen_float, -7.25)?;
        check_eq("[8c] seen_opt_str", &seen_str, &"custom-opt".to_string())?;
        check_eq(
            "[8c] seen_opt_status",
            &seen_status,
            &StatusCode::STATUS_DEGRADED,
        )?;
        println!("[PASS] 8. checkOptionalDefaults (8a, 8b, 8c)");
    }

    // 9. routeByKey
    {
        let mut named = HashMap::new();
        named.insert("main".to_string(), leaf_a.clone());
        let mut grouped = HashMap::new();
        grouped.insert(5, vec!["ord-1".to_string(), "ord-2".to_string()]);

        let record = MiddleRecord {
            record_id: 1_234_567_890_123,
            category: "orders".to_string(),
            status: StatusCode::STATUS_ACTIVE,
            common_meta: meta_a.clone(),
            primary_leaf: leaf_a.clone(),
            extra_leaves: vec![leaf_b.clone()],
            named_leaves: named,
            grouped_labels: grouped,
        };

        let (ret, echoed_route_key, echoed_record) = client
            .route_by_key(Context::new(), "shard-alpha-01".to_string(), record.clone())
            .await
            .map_err(|e| format!("[9] routeByKey RPC error: {}", e))?;

        check_eq("[9] ret", &ret, &137)?;
        check_eq(
            "[9] echoed_route_key",
            &echoed_route_key,
            &"shard-alpha-01".to_string(),
        )?;
        // Explicit field-by-field check of all 8 MiddleRecord fields (not keyed PartialEq!)
        check_middle_record_eq("[9] echoed_record", &echoed_record, &record)?;

        // Also assert keyed PartialEq semantics from key[MiddleRecord, recordId, category]
        let mut same_key_diff_status = echoed_record.clone();
        same_key_diff_status.status = StatusCode::STATUS_FAILED;
        if echoed_record != same_key_diff_status {
            return Err(
                "[9] keyed PartialEq failed: same (record_id, category) with different status should compare equal"
                    .to_string(),
            );
        }
        let mut diff_key = echoed_record.clone();
        diff_key.category = "other-category".to_string();
        if echoed_record == diff_key {
            return Err(
                "[9] keyed PartialEq failed: different category should not compare equal"
                    .to_string(),
            );
        }
        println!("[PASS] 9. routeByKey");
    }

    // 10. batchAggregateCommon (10a, 10b)
    {
        // 10a: All COMMON_OK
        let mut h1 = HashMap::new();
        h1.insert("a".to_string(), "1".to_string());
        let m1 = CommonMeta {
            trace_id: "t-1".to_string(),
            source_lang: "cpp".to_string(),
            timestamp_ms: 1_700_000_001_000,
            status: CommonStatus::COMMON_OK,
            priority: 3,
            headers: h1,
        };

        let mut h2 = HashMap::new();
        h2.insert("b".to_string(), "2".to_string());
        let m2 = CommonMeta {
            trace_id: "t-2".to_string(),
            source_lang: "go".to_string(),
            timestamp_ms: 1_700_000_005_000,
            status: CommonStatus::COMMON_OK,
            priority: 7,
            headers: h2,
        };

        let mut h3 = HashMap::new();
        h3.insert("c".to_string(), "3".to_string());
        let m3 = CommonMeta {
            trace_id: "t-3".to_string(),
            source_lang: "cpp".to_string(),
            timestamp_ms: 1_700_000_003_000,
            status: CommonStatus::COMMON_OK,
            priority: 5,
            headers: h3,
        };

        let (res_a, latest_a, overall_a) = client
            .batch_aggregate_common(
                Context::new(),
                vec![m1, m2.clone(), m3],
                CommonStatus::COMMON_CREATED,
            )
            .await
            .map_err(|e| format!("[10a] batchAggregateCommon RPC error: {}", e))?;

        check_eq("[10a] overall_status", &overall_a, &CommonStatus::COMMON_CREATED)?;
        check_common_meta_eq("[10a] latest_meta", &latest_a, &m2)?;
        let mut exp_lang_a = HashMap::new();
        exp_lang_a.insert("cpp".to_string(), 2);
        exp_lang_a.insert("go".to_string(), 1);
        let exp_res_a = CommonResult {
            status: CommonStatus::COMMON_CREATED,
            processed_count: 3,
            total_score: 1501,
            summary: "count=3,score=1501,tag=interop-common-v1".to_string(),
            trace_ids: vec!["t-1".to_string(), "t-2".to_string(), "t-3".to_string()],
            lang_counts: exp_lang_a,
        };
        check_common_result_eq("[10a] res", &res_a, &exp_res_a)?;

        // 10b: Mixed statuses -> COMMON_PARTIAL
        let (res_b, latest_b, overall_b) = client
            .batch_aggregate_common(
                Context::new(),
                vec![meta_a.clone(), meta_b.clone()],
                CommonStatus::COMMON_OK,
            )
            .await
            .map_err(|e| format!("[10b] batchAggregateCommon RPC error: {}", e))?;

        check_eq("[10b] overall_status", &overall_b, &CommonStatus::COMMON_PARTIAL)?;
        check_common_meta_eq("[10b] latest_meta", &latest_b, &meta_b)?;
        let mut exp_lang_b = HashMap::new();
        exp_lang_b.insert("client".to_string(), 1);
        exp_lang_b.insert("worker".to_string(), 1);
        let exp_res_b = CommonResult {
            status: CommonStatus::COMMON_PARTIAL,
            processed_count: 2,
            total_score: 3001,
            summary: "count=2,score=3001,tag=interop-common-v1".to_string(),
            trace_ids: vec!["trace-001".to_string(), "trace-002".to_string()],
            lang_counts: exp_lang_b,
        };
        check_common_result_eq("[10b] res", &res_b, &exp_res_b)?;
        println!("[PASS] 10. batchAggregateCommon (10a, 10b)");
    }

    Ok(())
}

#[tokio::main]
async fn main() -> ExitCode {
    let (host, port) = match parse_target() {
        Ok(hp) => hp,
        Err(e) => {
            eprintln!("[FAIL] argument error: {}", e);
            return ExitCode::FAILURE;
        }
    };

    match run_suite(&host, &port).await {
        Ok(()) => {
            println!("RUST_CLIENT_OK {}:{}", host, port);
            ExitCode::SUCCESS
        }
        Err(e) => {
            eprintln!("[FAIL] {}", e);
            ExitCode::FAILURE
        }
    }
}
