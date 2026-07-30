$env:PATH = "C:\Program Files\Go\bin;" + $env:PATH
cd D:\Mini-DST
$r1 = Get-Content results1.json | ConvertFrom-Json
$r2 = Get-Content results2.json | ConvertFrom-Json
for ($i=0; $i -lt $r1.Count; $i++) {
    $s1 = $r1[$i]
    $s2 = $r2[$i]
    if ($s1.Passed -ne $s2.Passed -or $s1.Seed -ne $s2.Seed) {
        "Mismatch at index $i: seed1=$($s1.Seed) passed1=$($s1.Passed) seed2=$($s2.Seed) passed2=$($s2.Passed)"
    }
}