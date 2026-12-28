# 变异探针基线（internal/dsv 与 internal/xlsx）

- 日期：2026-12-27
- 基线提交：`6a03ae9`
- 关联计划：`docs/_archive/implemented/2026-12-26-gains-development-plan.md` P4 4.1
- 脚本：`scripts/mutation_probe.py`（单测 `scripts/test_mutation_probe.py`）

## 实测结果

两包各自单独跑完整探针（`--time-budget 1500`，避开合并运行的预算挤占）：

| 包 | 变异体 | killed | survived | invalid | skipped | 分数 | 耗时 |
| --- | --- | --- | --- | --- | --- | --- | --- |
| `internal/dsv` | 130 | 67 | 59 | 4 | 0 | 53.2% | 682.0s |
| `internal/xlsx` | 172 | 85 | 87 | 0 | 0 | 49.4% | 644.9s |

分数 = killed / (killed + survived)，编译失败的变异体记 invalid，不进分母。

## 默认阈值与预算

- `DEFAULT_THRESHOLD = 45.0`：比两包中较低的实测（49.4%）低约 4 个百分点，留出单次改动与机器负载带来的波动余量；高于 45% 说明新测试确实杀掉了原先存活的变异体，此时应重跑本基线并上调。
- `DEFAULT_TIME_BUDGET = 1800`：两包合计约 1327s，预算留约 1.35 倍余量。
- 原定的 70% 目标与 900s 预算与实测不符：900s 时 xlsx 只跑到 1 个变异体、其余 171 个被 skipped，却报 100% PASS，属于假阳性；因此把预算提到 1800s 并把阈值下调到 45%。上调阈值时须同步改本文件并在提交说明里写 `threshold 45 -> X`；下调须在脚本常量旁注释原因。
- 2026-12-28 修复假绿判定：`mutation_probe.py` 的 `verdict`/`report` 现在对 `skipped > 0` 或已执行（killed + survived）少于 `MIN_EXECUTED` 的批次直接判 FAIL（退出码 1），行尾标注 `(incomplete: N skipped)` 或 `(no mutants executed)`；`test_mutation_probe.py` 补对应断言。部分执行的分数再高也不通过，预算不足时 nightly 会显式失败而不是报 100%。

## 运行方式

```
python -B scripts/mutation_probe.py                          # 两包，默认阈值 45%、预算 1800s
python -B scripts/mutation_probe.py internal/dsv             # 单包
python -B scripts/mutation_probe.py --list                   # 只列变异体
python -B scripts/mutation_probe.py --json mutation-results.json
python -B scripts/mutation_probe.py --time-budget 1500 --test-timeout 60
```

退出码：0 达标且所有变异体都已执行（`skipped == 0`），1 低于阈值、存在被跳过的变异体（有包未跑完）或一个变异体都未执行，2 参数错误。脚本只进 nightly 的 `mutation` job（`timeout-minutes: 45`，也可 `workflow_dispatch` 手动触发），不进 `verify_fast.py` 与阻塞 CI——单包约 11 分钟，不适合每次提交跑。

## 存活变异体分布

`internal/dsv` 的 59 个存活变异体：

- 按文件：`dsv.go` 27 个、`ops.go` 32 个。
- 按算子：`|| -> &&` 11、`< -> <=` 11、`>= -> >` 9、`== -> !=` 8、`> -> >=` 7、`&& -> ||` 6、`false -> true` 3、`true -> false` 2、`!= -> ==` 1、`<= -> <` 1。
- 行号：`dsv.go` 45/51/59/88/100/123/127/133/147/150/151/167/192/214/224/226/256/259；`ops.go` 16/33/48/65/83/101/104/106/130/139/142/159/164/196/236/244/288。

这些位置集中在解析边界（引号、分隔符、换行、空值、表头判定）与行列边界比较，属于补单测最划算的区域。`internal/xlsx` 的 87 个存活变异体尚未逐条分类，下次补测试前先按 `--json` 导出核对。

## 限制

- 探针只做行内运算符与布尔字面量替换，不覆盖删条件块、换返回值等更大粒度的变异，分数不能直接当覆盖率看。
- 阈值 45% 来自单次完整实测，多次运行的方差未测。
- nightly 结果只作趋势与回归信号；阈值或预算变化须先更新本文件。
