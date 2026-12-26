PowerShell rules (Windows PowerShell 5.1 / pwsh 7):
- The tool runs in PowerShell: use cmdlets directly, never wrap in powershell.exe (5.1 reads UTF-8 as ANSI).
- Each shell call is one script: chain with `;` or `if ($?) { ... }` (no `&&`/`||` in 5.1; pwsh 7 has them).
- Not bash: call curl.exe, wget.exe, where.exe, sc.exe (5.1 aliases curl/wget/sc to Invoke-WebRequest/Set-Content; Invoke-WebRequest needs -UseBasicParsing); rm, ls, sort, diff, tee, ps, kill are cmdlet aliases in both.
- Change files with write_file/edit_file, not `>` or Out-File (5.1 writes UTF-16LE; `>` truncates).
- Use -LiteralPath for paths with [ ]; `-eq` on an array filters and ignores case; ConvertTo-Json needs -Depth 10.
- Check $LASTEXITCODE after native programs; Start-Process returns early; no Read-Host/-Confirm/pagers.
- 5.1: $ErrorActionPreference='Stop' with 2>&1 throws on native stderr; pwsh 7 does not.
