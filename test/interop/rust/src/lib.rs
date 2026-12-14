#[path = "gen/common.rs"]
pub mod common;
#[path = "gen/complex.rs"]
pub mod complex;

use std::collections::HashMap;

use common::interop_common::{CommonMeta, CommonStatus};
use complex::interop_test::{LeafDetail, MiddleRecord, RootEnvelope, StatusCode, COMPLEX_SCHEMA_VERSION};

pub const SERVANT_OBJ: &str = "InteropTest.ComplexServer.ComplexObj";
pub const DEFAULT_ADDR: &str = "127.0.0.1:19103";

pub fn build_leaf_a() -> LeafDetail {
    LeafDetail {
        flag: true,
        b_val: -42,
        ub_val: 250,
        s_val: -12345,
        us_val: 60000,
        i_val: -987654321,
        ui_val: 3_000_000_000,
        l_val: -9_000_000_000_123,
        f_val: 3.25,
        d_val: -123456.625,
        str_val: "hello-tars-跨语言-🚀".to_string(),
        binary_payload: vec![0x00, 0x01, 0x7f, 0x80, 0xfe, 0xff],
        opt_bool: false,
        opt_neg_int: 777,
        opt_float: -1.5,
        opt_str: "custom-leaf-a".to_string(),
        opt_status: StatusCode::STATUS_DEGRADED,
    }
}

pub fn build_leaf_b() -> LeafDetail {
    LeafDetail {
        flag: false,
        b_val: 127,
        ub_val: 0,
        s_val: 32767,
        us_val: 1024,
        i_val: 42,
        ui_val: 4_294_967_290,
        l_val: 9_000_000_000_999,
        f_val: -0.5,
        d_val: 98765.125,
        str_val: "leaf-b-中文".to_string(),
        binary_payload: vec![0xaa, 0x55, 0x00],
        opt_bool: true,
        opt_neg_int: -42,
        opt_float: 2.5,
        opt_str: "default-leaf".to_string(),
        opt_status: StatusCode::STATUS_PENDING,
    }
}

pub fn build_meta_a() -> CommonMeta {
    let mut headers = HashMap::new();
    headers.insert("x-env".to_string(), "interop".to_string());
    headers.insert("x-empty".to_string(), "".to_string());
    CommonMeta {
        trace_id: "trace-001".to_string(),
        source_lang: "client".to_string(),
        timestamp_ms: 1_700_000_001_000,
        status: CommonStatus::COMMON_OK,
        priority: 10,
        headers,
    }
}

pub fn build_meta_b() -> CommonMeta {
    let mut headers = HashMap::new();
    headers.insert("x-role".to_string(), "batch".to_string());
    CommonMeta {
        trace_id: "trace-002".to_string(),
        source_lang: "worker".to_string(),
        timestamp_ms: 1_700_000_002_500,
        status: CommonStatus::COMMON_CREATED,
        priority: 20,
        headers,
    }
}

pub fn build_computed_outputs(
    base_int: i32,
    delta_long: i64,
    label: &str,
) -> (String, i64, Vec<i32>, MiddleRecord, RootEnvelope) {
    let sum_out = (base_int as i64) + delta_long;
    let sequence_out = vec![base_int, base_int + 1, base_int + 2];

    let computed_leaf = LeafDetail {
        flag: true,
        b_val: 7,
        ub_val: 200,
        s_val: -300,
        us_val: 40000,
        i_val: base_int,
        ui_val: 3_000_000_100,
        l_val: sum_out,
        f_val: 1.25,
        d_val: 2.5,
        str_val: label.to_string(),
        binary_payload: vec![0x01, 0x02, 0x7f, 0x80, 0xff],
        opt_bool: true,
        opt_neg_int: -42,
        opt_float: 2.5,
        opt_str: "default-leaf".to_string(),
        opt_status: StatusCode::STATUS_PENDING,
    };

    let mut meta_headers = HashMap::new();
    meta_headers.insert("src".to_string(), "compute".to_string());
    let computed_meta = CommonMeta {
        trace_id: format!("out-{}", label),
        source_lang: "server".to_string(),
        timestamp_ms: sum_out,
        status: CommonStatus::COMMON_CREATED,
        priority: 9,
        headers: meta_headers,
    };

    let mut named_leaves = HashMap::new();
    named_leaves.insert("primary".to_string(), computed_leaf.clone());
    let mut grouped_labels = HashMap::new();
    grouped_labels.insert(base_int, vec![label.to_string(), "seq".to_string()]);

    let middle_out = MiddleRecord {
        record_id: sum_out,
        category: label.to_string(),
        status: StatusCode::STATUS_ACTIVE,
        common_meta: computed_meta.clone(),
        primary_leaf: computed_leaf.clone(),
        extra_leaves: vec![computed_leaf],
        named_leaves,
        grouped_labels,
    };

    let mut record_index = HashMap::new();
    record_index.insert("main".to_string(), middle_out.clone());

    let root_out = RootEnvelope {
        envelope_id: format!("root-{}", label),
        schema_version: COMPLEX_SCHEMA_VERSION,
        primary_record: middle_out.clone(),
        history_records: vec![middle_out.clone()],
        record_index,
        envelope_meta: computed_meta,
        tags: vec![label.to_string(), "computed".to_string()],
        note: format!("computed:{}", label),
    };

    let ret = format!("{}={}", label, sum_out);
    (ret, sum_out, sequence_out, middle_out, root_out)
}
