#!/usr/bin/env bash
# Checks statement coverage in a Go coverage profile, overall and per package,
# and prints a Markdown table.
#
# Usage: check-coverage.sh [profile]   (default: coverage.out)
#
# COVERAGE_MIN (default 90) is the minimum for the total and for each package.
# main packages are excluded from the per-package check: they only call into
# internal packages.
set -euo pipefail

profile="${1:-coverage.out}"
min="${COVERAGE_MIN:-90}"

# Per-package minimums that differ from COVERAGE_MIN, as "import/path=percent".
# Each one needs a reason.
overrides=()

if [[ ! -f "${profile}" ]]; then
	echo "coverage profile ${profile} not found" >&2
	exit 1
fi

main_packages="$(go list -f '{{if eq .Name "main"}}{{.ImportPath}}{{end}}' ./...)"

# Profile lines look like "import/path/file.go:1.2,3.4 statements count". A
# block can appear more than once; it counts as covered if any copy is.
awk -v min="${min}" -v mains="${main_packages}" -v overrides="${overrides[*]-}" '
BEGIN {
	split(mains, m, "\n")
	for (i in m) if (m[i] != "") excluded[m[i]] = 1
	n = split(overrides, o, " ")
	for (i = 1; i <= n; i++) {
		split(o[i], kv, "=")
		override[kv[1]] = kv[2]
	}
	failed = 0
}
NR == 1 && /^mode:/ { next }
{
	block = $1
	stmts[block] = $2
	if ($3 > 0) covered[block] = 1
}
END {
	for (block in stmts) {
		file = block
		sub(/:.*/, "", file)
		pkg = file
		sub(/\/[^\/]*$/, "", pkg)
		total += stmts[block]
		pkgTotal[pkg] += stmts[block]
		if (block in covered) {
			hit += stmts[block]
			pkgHit[pkg] += stmts[block]
		}
	}

	print "| Package | Coverage | Minimum | |"
	print "| --- | ---: | ---: | --- |"
	count = 0
	for (pkg in pkgTotal) names[++count] = pkg
	# Insertion sort keeps the table stable without gawk extensions.
	for (i = 2; i <= count; i++) {
		v = names[i]
		for (j = i - 1; j > 0 && names[j] > v; j--) names[j + 1] = names[j]
		names[j + 1] = v
	}
	for (i = 1; i <= count; i++) {
		pkg = names[i]
		pct = 100 * pkgHit[pkg] / pkgTotal[pkg]
		if (pkg in excluded) {
			printf "| `%s` | %.1f%% | | main package, not checked |\n", pkg, pct
			continue
		}
		want = (pkg in override) ? override[pkg] : min
		status = "ok"
		if (pct < want) {
			status = "**below minimum**"
			failed = 1
		}
		printf "| `%s` | %.1f%% | %s%% | %s |\n", pkg, pct, want, status
	}
	pct = (total > 0) ? 100 * hit / total : 0
	status = "ok"
	if (pct < min) {
		status = "**below minimum**"
		failed = 1
	}
	printf "| **total** | %.1f%% | %s%% | %s |\n", pct, min, status
	exit failed
}
' "${profile}"
