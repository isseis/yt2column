#!/bin/bash
set -euo pipefail

usage() {
  echo "Usage:" >&2
  echo "  $0 measure <base-commit> <compared-commit>" >&2
  echo "  $0 evaluate <measure-dir>" >&2
  exit 2
}

[ $# -lt 1 ] && usage
subcmd="$1"
shift

case "$subcmd" in
  measure)
    [ $# -ne 2 ] && usage
    base=$(git --no-replace-objects rev-parse --verify "${1}^{commit}") || {
      echo "FAIL: cannot resolve base commit: $1" >&2
      exit 1
    }
    commit=$(git --no-replace-objects rev-parse --verify "${2}^{commit}") || {
      echo "FAIL: cannot resolve compared commit: $2" >&2
      exit 1
    }
    repo_root=$(git rev-parse --show-toplevel) || {
      echo "FAIL: cannot determine repository root" >&2
      exit 1
    }

    clone_dir=""
    cleanup() {
      if [ -n "$clone_dir" ] && [ -d "$clone_dir" ]; then
        rm -rf "$clone_dir"
      fi
    }
    trap cleanup EXIT
    trap 'exit 130' INT
    trap 'exit 143' TERM
    trap 'exit 129' HUP

    out_dir=$(mktemp -d "${TMPDIR:-/tmp}/cache-set-measure.XXXXXX")
    clone_dir=$(mktemp -d "${TMPDIR:-/tmp}/cache-set-clone.XXXXXX")

    # Local-path clone uses no network and leaves the caller's worktree untouched.
    git clone --no-checkout --quiet "$repo_root" "$clone_dir"

    measure_one() {
      local label="$1"
      local rev="$2"

      git -C "$clone_dir" checkout --force --quiet "$rev"
      git -C "$clone_dir" clean -fdx -q

      printf '%s\n' "$rev" > "$out_dir/${label}.commit"

      local rc=0
      (cd "$clone_dir" && go list -tags test ./...) > "$out_dir/${label}.pkgs" 2> "$out_dir/${label}.golist_err" || rc=$?
      printf '%s\n' "$rc" > "$out_dir/${label}.golist_rc"

      rc=0
      (cd "$clone_dir" && make test) > "$out_dir/${label}.maketest_out" 2>&1 || rc=$?
      printf '%s\n' "$rc" > "$out_dir/${label}.maketest_rc"

      local gotest_cmd=""
      gotest_cmd=$( (cd "$clone_dir" && make -n test) | awk '!found && /^go test / { print; found=1 }' )
      printf '%s\n' "$gotest_cmd" > "$out_dir/${label}.gotest_cmd"

      if [ -n "$gotest_cmd" ]; then
        # Split the simple go test command into words without eval.
        local -a cmd_args
        IFS=' ' read -r -a cmd_args <<< "$gotest_cmd"
        rc=0
        (cd "$clone_dir" && "${cmd_args[@]}") > "$out_dir/${label}.gotest_out" 2>&1 || rc=$?
        printf '%s\n' "$rc" > "$out_dir/${label}.gotest_rc"
      else
        : > "$out_dir/${label}.gotest_out"
        printf '1\n' > "$out_dir/${label}.gotest_rc"
      fi
    }

    measure_one "base" "$base"
    measure_one "head" "$commit"

    echo "MEASURE_DIR=${out_dir}"
    ;;

  evaluate)
    [ $# -ne 1 ] && usage
    dir="$1"
    if [ ! -d "$dir" ]; then
      echo "FAIL result-lines: measure directory not found: $dir"
      exit 1
    fi

    for label in base head; do
      for suffix in commit pkgs golist_rc maketest_rc gotest_rc gotest_out; do
        if [ ! -r "${dir}/${label}.${suffix}" ]; then
          echo "FAIL result-lines: missing file ${label}.${suffix}"
          exit 1
        fi
      done
    done

    base_commit=$(cat "${dir}/base.commit")
    head_commit=$(cat "${dir}/head.commit")

    awk -v dir="$dir" -v base_commit="$base_commit" -v head_commit="$head_commit" '
      function read_one(path,    val, rc) {
        rc = (getline val < path)
        close(path)
        if (rc <= 0) return ""
        return val
      }
      function check_side(label, pkgs, counts, cached, uncached,    pfile, ofile, line, p, n_pkgs, rc_gl, rc_mt, rc_gt) {
        rc_gl = read_one(dir "/" label ".golist_rc")
        rc_mt = read_one(dir "/" label ".maketest_rc")
        rc_gt = read_one(dir "/" label ".gotest_rc")
        if (rc_gl != "0" || rc_mt != "0" || rc_gt != "0") {
          printf "  %s: non-zero exit (golist=%s maketest=%s gotest=%s)\n", label, rc_gl, rc_mt, rc_gt
          return 0
        }
        pfile = dir "/" label ".pkgs"
        n_pkgs = 0
        while ((getline line < pfile) > 0) {
          if (line == "") continue
          n_pkgs++
          pkgs[line] = 1
          counts[line] = 0
        }
        close(pfile)
        if (n_pkgs == 0) {
          printf "  %s: go list returned 0 packages\n", label
          return 0
        }
        ofile = dir "/" label ".gotest_out"
        while ((getline line < ofile) > 0) {
          if (line ~ /^(ok|\?)[[:space:]]+/) {
            split(line, f, /[[:space:]]+/)
            p = f[2]
            if (p in pkgs) {
              counts[p]++
              if (f[1] == "ok" && f[3] == "(cached)") {
                cached[p] = 1
              }
            }
          }
        }
        close(ofile)
        for (p in pkgs) {
          if (counts[p] != 1) {
            printf "  %s: package %s has %d result line(s), want 1\n", label, p, counts[p]
            return 0
          }
          if (!(p in cached)) {
            uncached[p] = 1
          }
        }
        return 1
      }
      function print_sorted_set(prefix, set,    arr, n, i, j, tmp) {
        n = 0
        for (p in set) {
          n++
          arr[n] = p
        }
        for (i = 2; i <= n; i++) {
          tmp = arr[i]
          j = i - 1
          while (j >= 1 && arr[j] > tmp) {
            arr[j + 1] = arr[j]
            j--
          }
          arr[j + 1] = tmp
        }
        printf "%s", prefix
        if (n == 0) {
          printf " (none)"
        } else {
          for (i = 1; i <= n; i++) printf " %s", arr[i]
        }
        printf "\n"
      }
      BEGIN {
        overall = 0
        ok_b = check_side("base", b_pkgs, b_cnt, b_cached, b_uncached)
        ok_h = check_side("head", h_pkgs, h_cnt, h_cached, h_uncached)
        if (ok_b && ok_h) {
          print "PASS result-lines"
        } else {
          print "FAIL result-lines"
          overall = 1
        }

        b_cached_n = 0
        for (p in b_cached) b_cached_n++
        if (ok_b && b_cached_n >= 1) {
          printf "PASS base-cache-works: %d cached package(s) at base\n", b_cached_n
        } else {
          printf "FAIL base-cache-works: %d cached package(s) at base\n", b_cached_n
          overall = 1
        }

        if (ok_b && ok_h) {
          extra = ""
          for (p in h_uncached) {
            if (!(p in b_uncached)) {
              extra = extra " " p
            }
          }
          if (extra == "") {
            print "PASS subset"
          } else {
            printf "FAIL subset: extra uncached package(s) at head:%s\n", extra
            overall = 1
          }
        } else {
          print "FAIL subset: skipped due to result-lines failure"
          overall = 1
        }

        print_sorted_set("base (" base_commit ") uncached:", b_uncached)
        print_sorted_set("head (" head_commit ") uncached:", h_uncached)

        exit overall
      }
    '
    ;;

  *)
    usage
    ;;
esac
