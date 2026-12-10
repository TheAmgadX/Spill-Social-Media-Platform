#!/usr/bin/env python3
"""Aggregate per-endpoint k6 stress JSON files into a capacity & user-estimation report."""

import argparse
import glob
import json
import os
import sys

# Default realistic request frequency per active online user (requests / second / user).
# For example, 0.05 req/s == 1 request every 20 seconds per active user.
DEFAULT_USER_RATES = {
    "health": 0.01,
    "root": 0.005,
    "metrics": 0.002,
    "feed": 0.05,
    "get_profile": 0.03,
    "user_posts": 0.03,
    "get_post": 0.04,
    "list_comments": 0.03,
    "followers": 0.01,
    "following": 0.01,
    "search_users": 0.015,
    "search_posts": 0.015,
    "search_comments": 0.01,
    "get_me": 0.02,
    "patch_me": 0.002,
    "notifications": 0.03,
    "unread_count": 0.05,
    "mark_all_read": 0.005,
    "create_post": 0.005,
    "update_post": 0.002,
    "delete_post": 0.001,
    "restore_post": 0.0005,
    "like": 0.02,
    "unlike": 0.005,
    "create_comment": 0.01,
    "delete_comment": 0.001,
    "share": 0.005,
    "repost": 0.005,
    "follow": 0.005,
    "unfollow": 0.002,
    "hide_post": 0.002,
    "unhide_post": 0.001,
    "hidden_posts": 0.002,
    "deleted_posts": 0.002,
    "block_user": 0.001,
    "unblock_user": 0.0005,
    "blocked_list": 0.002,
    "history": 0.005,
    "feedback": 0.0005,
    "request_code": 0.002,
    "verify_wrong": 0.002,
    "refresh_no_cookie": 0.005,
}


def load_reports(results_dir: str) -> list[dict]:
    reports = []
    for path in sorted(glob.glob(os.path.join(results_dir, "stress-*.json"))):
        with open(path, "r", encoding="utf-8") as fh:
            data = json.load(fh)
        data["_file"] = os.path.basename(path)
        reports.append(data)
    return reports


def estimate_users(max_healthy_rps: float, endpoint: str) -> int | None:
    rate = DEFAULT_USER_RATES.get(endpoint)
    if not rate or rate <= 0:
        return None
    return int(max_healthy_rps / rate)


def build_summary(reports: list[dict]) -> dict:
    rows = []
    bottleneck = None

    for rep in reports:
        ep = rep["endpoint"]
        max_healthy = rep.get("max_healthy_rps", 0) or 0
        details = rep.get("max_healthy_details") or {}
        est_users = estimate_users(max_healthy, ep)
        row = {
            "endpoint": ep,
            "duration_sec": rep.get("duration_sec"),
            "max_healthy_rps": max_healthy,
            "actual_rps_at_max": details.get("actual_rps", 0),
            "p95_ms_at_max": details.get("p95_ms", 0),
            "med_ms_at_max": details.get("med_ms", 0),
            "breaking_rps": rep.get("breaking_rps"),
            "crash_rps": rep.get("crash_rps"),
            "est_concurrent_users": est_users,
            "assumed_rps_per_user": DEFAULT_USER_RATES.get(ep),
        }
        rows.append(row)
        if est_users is not None:
            if bottleneck is None or est_users < bottleneck["est_concurrent_users"]:
                bottleneck = row

    return {
        "endpoints_tested": len(rows),
        "bottleneck_endpoint": bottleneck["endpoint"] if bottleneck else None,
        "estimated_max_concurrent_users": bottleneck["est_concurrent_users"] if bottleneck else None,
        "endpoints": rows,
    }


def render_markdown(summary: dict) -> str:
    lines = [
        "# Spill API Per-Endpoint Stress & Capacity Report",
        "",
        f"- **Endpoints tested:** {summary['endpoints_tested']}",
    ]
    if summary["bottleneck_endpoint"] is not None:
        lines.append(
            f"- **Estimated Max Concurrent Active Users:** **{summary['estimated_max_concurrent_users']}** "
            f"(bottlenecked by `{summary['bottleneck_endpoint']}`)"
        )
    lines.extend([
        "",
        "| Endpoint | Max Healthy req/s | Actual req/s | p95 at Max (ms) | Breaking req/s | Crash req/s | Assumed req/s/user | Est. Active Users |",
        "| :--- | :---: | :---: | :---: | :---: | :---: | :---: | :---: |",
    ])

    for r in summary["endpoints"]:
        brk = str(r["breaking_rps"]) if r["breaking_rps"] is not None else "not reached"
        crsh = str(r["crash_rps"]) if r["crash_rps"] is not None else "not reached"
        rate = f"{r['assumed_rps_per_user']:.4f}" if r["assumed_rps_per_user"] is not None else "-"
        users = str(r["est_concurrent_users"]) if r["est_concurrent_users"] is not None else "-"
        lines.append(
            f"| `{r['endpoint']}` | {r['max_healthy_rps']} | {r['actual_rps_at_max']} | "
            f"{r['p95_ms_at_max']} | {brk} | {crsh} | {rate} | {users} |"
        )

    lines.extend([
        "",
        "> Note: `Max Healthy req/s` is the highest stepped arrival rate meeting the p(95) SLO, "
        "`<= 1%` error rate, `0%` crashes, and `>= 85%` achieved target throughput. "
        "`Crash req/s` is the first rate where `>= 5%` 5xx/connection/timeout errors or complete saturation occurred.",
        "",
    ])
    return "\n".join(lines)


def main() -> int:
    parser = argparse.ArgumentParser(description="Summarize k6 per-endpoint stress results.")
    parser.add_argument("results_dir", help="Directory containing stress-*.json files")
    parser.add_argument("--out-json", help="Path to write JSON summary")
    parser.add_argument("--out-md", help="Path to write Markdown report")
    args = parser.parse_args()

    reports = load_reports(args.results_dir)
    if not reports:
        print(f"No stress-*.json files found in {args.results_dir}", file=sys.stderr)
        return 1

    summary = build_summary(reports)
    md = render_markdown(summary)
    print(md)

    if args.out_json:
        with open(args.out_json, "w", encoding="utf-8") as fh:
            json.dump(summary, fh, indent=2)
    if args.out_md:
        with open(args.out_md, "w", encoding="utf-8") as fh:
            fh.write(md)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
