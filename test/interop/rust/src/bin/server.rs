use std::collections::HashMap;
use std::io::{self, Write};

use async_trait::async_trait;
use tars_complex_interop_rust::common::interop_common::{
    CommonMeta, CommonResult, CommonStatus, COMMON_NAMESPACE_TAG, COMMON_PROTOCOL_VERSION,
};
use tars_complex_interop_rust::complex::interop_test::{
    ComplexService, ComplexServiceServant, LeafDetail, MiddleRecord, RootEnvelope, StatusCode,
    COMPLEX_SCHEMA_VERSION, COMPLEX_SERVICE_NAME,
};
use tars_complex_interop_rust::{build_computed_outputs, DEFAULT_ADDR, SERVANT_OBJ};
use tars_core::{Context, Result};
use tars_rpc::Application;

#[derive(Default)]
struct ComplexServiceImpl;

fn count_leaves(m: &MiddleRecord) -> i32 {
    (1 + m.extra_leaves.len() + m.named_leaves.len()) as i32
}

#[async_trait]
impl ComplexService for ComplexServiceImpl {
    async fn echo_scalars(&self, _ctx: &Context, req: LeafDetail) -> Result<(i32, LeafDetail)> {
        #[cfg(feature = "push")]
        if req.str_val == "interop-push-probe" {
            use tars_complex_interop_rust::complex::interop_test::PushNotice;
            use tars_core::codec::{Buffer, TarsStruct};
            let mut buf = Buffer::new();
            PushNotice { seq: req.i_val, text: "push".into() }.write_to(&mut buf)?;
            tars_rpc::PushServer::send_current(_ctx, &buf.into_bytes())?;
        }
        if req.str_val == "interop-oneway-probe" {
            eprintln!("RPC_ONEWAY_EXECUTED");
        }
        let orig_i_val = req.i_val;
        let mut rsp = req;
        rsp.i_val = rsp.i_val.wrapping_add(1);
        rsp.ui_val = rsp.ui_val.wrapping_add(1);
        rsp.str_val = format!("echo:{}", rsp.str_val);
        Ok((orig_i_val, rsp))
    }

    async fn handle_enum_and_const(
        &self,
        _ctx: &Context,
        input_status: StatusCode,
        step: i32,
    ) -> Result<(StatusCode, StatusCode, i32, String)> {
        let next_status = match input_status {
            StatusCode::STATUS_UNKNOWN => StatusCode::STATUS_ACTIVE,
            StatusCode::STATUS_ACTIVE => StatusCode::STATUS_PENDING,
            StatusCode::STATUS_PENDING => StatusCode::STATUS_DEGRADED,
            StatusCode::STATUS_DEGRADED => StatusCode::STATUS_FAILED,
            StatusCode::STATUS_FAILED => StatusCode::STATUS_ARCHIVED,
            _ => StatusCode::STATUS_UNKNOWN,
        };
        let schema_version = COMPLEX_SCHEMA_VERSION;
        let service_name = COMPLEX_SERVICE_NAME.to_string();
        let ret = if step > 0 { next_status } else { input_status };
        Ok((ret, next_status, schema_version, service_name))
    }

    async fn process_binary_and_vectors(
        &self,
        _ctx: &Context,
        raw_bytes: Vec<u8>,
        numbers: Vec<i32>,
        texts: Vec<String>,
        leaves: Vec<LeafDetail>,
    ) -> Result<(i32, Vec<u8>, Vec<i32>, Vec<String>, Vec<LeafDetail>)> {
        let total = (raw_bytes.len() + numbers.len() + texts.len() + leaves.len()) as i32;
        let mut reversed_bytes = raw_bytes;
        reversed_bytes.reverse();
        let doubled_numbers: Vec<i32> = numbers.into_iter().map(|n| n * 2).collect();
        let tagged_texts: Vec<String> = texts.into_iter().map(|s| format!("v:{}", s)).collect();
        Ok((total, reversed_bytes, doubled_numbers, tagged_texts, leaves))
    }

    async fn transform_nested_maps(
        &self,
        _ctx: &Context,
        str_map: HashMap<String, String>,
        grouped_map: HashMap<i32, Vec<String>>,
        leaf_map: HashMap<String, LeafDetail>,
    ) -> Result<(
        i32,
        HashMap<String, String>,
        HashMap<i32, Vec<String>>,
        HashMap<String, LeafDetail>,
    )> {
        let total = (str_map.len() + grouped_map.len() + leaf_map.len()) as i32;
        let mut out_str_map = str_map;
        out_str_map.insert("server_echo".to_string(), "ok".to_string());
        Ok((total, out_str_map, grouped_map, leaf_map))
    }

    async fn process_deep_struct(
        &self,
        _ctx: &Context,
        req: RootEnvelope,
        server_tag: String,
    ) -> Result<(RootEnvelope, i32)> {
        let total_leaf_count = count_leaves(&req.primary_record)
            + req.history_records.iter().map(count_leaves).sum::<i32>()
            + req
                .record_index
                .values()
                .map(count_leaves)
                .sum::<i32>();

        let mut rsp = req;
        rsp.tags.push(server_tag.clone());
        rsp.note = format!("{}|{}", rsp.note, server_tag);
        rsp.primary_record.status = StatusCode::STATUS_ACTIVE;
        Ok((rsp, total_leaf_count))
    }

    async fn compute_with_out_params(
        &self,
        _ctx: &Context,
        base_int: i32,
        delta_long: i64,
        label: String,
    ) -> Result<(String, i64, Vec<i32>, MiddleRecord, RootEnvelope)> {
        Ok(build_computed_outputs(base_int, delta_long, &label))
    }

    async fn void_with_out_only(
        &self,
        _ctx: &Context,
        input_key: String,
        repeat_count: i32,
    ) -> Result<(String, Vec<u8>)> {
        let result_text = if repeat_count <= 0 {
            String::new()
        } else {
            vec![input_key.as_str(); repeat_count as usize].join("-")
        };
        let checksum_bytes = vec![
            0x00,
            (repeat_count & 0x7f) as u8,
            0x7f,
            0x80,
            0xff,
        ];
        Ok((result_text, checksum_bytes))
    }

    async fn check_optional_defaults(
        &self,
        _ctx: &Context,
        probe: LeafDetail,
    ) -> Result<(i32, bool, i32, f32, String, StatusCode)> {
        Ok((
            probe.i_val,
            probe.opt_bool,
            probe.opt_neg_int,
            probe.opt_float,
            probe.opt_str,
            probe.opt_status,
        ))
    }

    async fn route_by_key(
        &self,
        _ctx: &Context,
        route_key: String,
        record: MiddleRecord,
    ) -> Result<(i32, String, MiddleRecord)> {
        let ret = (route_key.len() as i32) + ((record.record_id % 1000) as i32);
        Ok((ret, route_key, record))
    }

    async fn batch_aggregate_common(
        &self,
        _ctx: &Context,
        batch: Vec<CommonMeta>,
        target_status: CommonStatus,
    ) -> Result<(CommonResult, CommonMeta, CommonStatus)> {
        let processed_count = batch.len() as i32;
        let mut total_score = COMMON_PROTOCOL_VERSION as i64;
        let mut trace_ids = Vec::with_capacity(batch.len());
        let mut lang_counts: HashMap<String, i32> = HashMap::new();
        let mut latest_meta = CommonMeta::default();
        let mut has_latest = false;
        let mut all_ok = true;

        for item in &batch {
            total_score += (item.priority as i64) * 100;
            trace_ids.push(item.trace_id.clone());
            *lang_counts.entry(item.source_lang.clone()).or_insert(0) += 1;
            if !has_latest || item.timestamp_ms >= latest_meta.timestamp_ms {
                latest_meta = item.clone();
                has_latest = true;
            }
            if item.status != CommonStatus::COMMON_OK {
                all_ok = false;
            }
        }

        let overall_status = if batch.is_empty() {
            CommonStatus::COMMON_FAILED
        } else if all_ok {
            target_status
        } else {
            CommonStatus::COMMON_PARTIAL
        };

        let summary = format!(
            "count={},score={},tag={}",
            processed_count, total_score, COMMON_NAMESPACE_TAG
        );

        let res = CommonResult {
            status: overall_status,
            processed_count,
            total_score,
            summary,
            trace_ids,
            lang_counts,
        };
        Ok((res, latest_meta, overall_status))
    }
}

fn parse_bind_addr() -> String {
    let args: Vec<String> = std::env::args().skip(1).collect();
    match args.len() {
        0 => DEFAULT_ADDR.to_string(),
        1 => {
            if args[0].contains(':') {
                args[0].clone()
            } else {
                format!("127.0.0.1:{}", args[0])
            }
        }
        _ => format!("{}:{}", args[0], args[1]),
    }
}

#[tokio::main]
async fn main() -> Result<()> {
    let addr = parse_bind_addr();
    let app = Application::new();
    app.add_servant(
        SERVANT_OBJ,
        ComplexServiceServant::new(ComplexServiceImpl::default()),
        &addr,
    )?;
    println!("READY {}", addr);
    let _ = io::stdout().flush();
    app.run().await?;
    Ok(())
}
