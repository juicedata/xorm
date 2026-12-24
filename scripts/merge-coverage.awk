# Atomic profiles count executions of each source block across test runs.
FNR == 1 {
    if ($0 != "mode: atomic") {
        print FILENAME ": expected mode: atomic; regenerate the profile" > "/dev/stderr"
        failed = 1
        exit 1
    }
    next
}
NF != 3 || $2 !~ /^[0-9]+$/ || $3 !~ /^[0-9]+$/ {
    print FILENAME ": invalid coverage block at line " FNR > "/dev/stderr"
    failed = 1
    exit 1
}
{
    if ($1 in statements && statements[$1] != $2) {
        print FILENAME ": conflicting statement counts for " $1 > "/dev/stderr"
        failed = 1
        exit 1
    }
    if (!($1 in statements)) order[++n] = $1
    statements[$1] = $2
    hits[$1] += $3
}
END {
    if (failed) exit 1
    print "mode: atomic"
    for (i = 1; i <= n; i++) {
        block = order[i]
        printf "%s %d %.0f\n", block, statements[block], hits[block]
    }
}
