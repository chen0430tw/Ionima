# Python 原型（已归档）

路线 A 的真机栖居版，仅作机制对照，不属于 Ionima 正式实现。

注意：`live` 命令会读取真实主机的 CPU、内存、磁盘与键鼠空闲时间，与根目录 CLAUDE.md 的"不访问真实主机"相悖。
`sim` 命令与测试中的生命活动只用虚拟环境。

```sh
python -m ionima sim office
python -m pytest -q
```
