# 挖掘机生产线 Demo 数据：调研与设计

> 2026-11-30。目的：把一次挖机生产的真实工艺映射到 EMS 的设备台账、点检、保养、备件、维修、知识与 RAG 数据中，供演示与培训。
> 落库脚本：[`db/seeds/excavator_demo.sql`](../db/seeds/excavator_demo.sql)

## 1. 调研结论：一条挖机线怎么走

主流挖掘机智能工厂（卡特彼勒、中联重科、三一、雷沃等）都把制造过程拆成六个核心环节。中联重科公开资料明确称其挖掘机工厂打通了"**下料、焊接、机加、涂装、装配、调试**"六大核心制造环节，支持 70 余种型号混流生产；卡特彼勒在明尼苏达 Victoria 工厂则把大型结构件放到小型分装线上先做子总成，再进入总装，并对关键焊缝做超声检查。

| 阶段 | 做什么 | 典型设备 | 质量门 / 控制点 |
|---|---|---|---|
| 1 下料 | 钢板切割、坡口、折弯；钢板打码作为"身份证" | 激光切割机、等离子切割机、数控折弯机 | 首件断面质量、尺寸、批次二维码绑定 |
| 2 结构件焊接 | 下车 X 架/行走梁、平台、动臂、斗杆、铲斗的分装与总成焊 | 焊接机器人、焊接变位机、焊前预热炉、超声波探伤仪 | 焊丝烘干、气体流量、焊后 UT 抽检；Cat 强调机器人焊一致性 |
| 3 机加工 | 镗孔、铣面、轴承座与销孔精加工 | 龙门加工中心、数控镗铣床 | 尺寸精度、形位公差、刀具寿命 |
| 4 涂装 | 前处理、电泳、喷涂、烘干 | 前处理线、喷涂机器人、烘干炉 | 膜厚、色差、附着力；Robotic powder coat |
| 5 总装 | 发动机、液压、驾驶室、履带、管路；3D 平板作业指导 | 总装输送线、AGV、自动拧紧系统 | 扭矩曲线、拧紧记录、缺件防错 |
| 6 调试验收 | 液压/性能、淋雨、噪声与整机调试 | 整机性能测试台、液压测试台、淋雨检测房 | 连续多台合格才放行，质量数据归档 |

## 2. 卡特彼勒生产模式（CPS）参考点

- **CPS（Caterpillar Production System，2005）**：统一的"订单到交付"流程，目标同时改善安全、质量、成本、交付速度并扩充产能；分三类流程：Core（车间从需求计划到交付）、Governing（安全/质量/六西格玛度量）、Enabling（信息、人员、文化与价值流改善）。
- **精益 + 六西格玛**：价值流图、节拍、单件流、消除浪费；Cat 的六西格玛培训规模很大，并推广到供应商。
- **分装线策略**：复杂总装拆成小分装线，先做子总成再合装，缩短主线节拍。
- **质量内建**：焊缝机器人化 + 超声探伤；发动机要经约 80 个工位、3 次质量检查、2 次主测试才进入涂装。
- **数字化装配**：装配工用平板看 3D 作业指导；物流用条码/二维码绑定在制品与工时。

在 Demo 里我们把这些思想落实为：**六车间组织 + 每类设备的点检/保养模板 + 关键工位专责维修工 + 备件安全库存 + 质量事故知识库 + PDF 手册分片检索**。

## 3. 数据映射（脚本会创建）

| 生产概念 | EMS 实体 | Demo 数量 |
|---|---|---|
| 基地 / 工厂 | `bases` 复用 BASE-HQ；新工厂 `FAC-EXC` 挖掘机智能工厂 | 1 |
| 六阶段车间 | `workshops` WS-EXC-01…06 | 6 |
| 设备类型 | `equipment_types` 18 类（激光切割机、焊接机器人、涂装线、测试台…） | 18 |
| 生产设备 | `equipment` EXC-… 编码，含 QR、采购价、残值、停机损失、责任维修工 | 35 |
| 点检模板/项目 | `inspection_templates` + `inspection_items`（每类 3 项） | 18 / 54 |
| 保养计划/项目 | `maintenance_plans` + `maintenance_plan_items`（按阶段分一级/二级） | 18 / 54 |
| 备件与安全库存 | `spare_parts` + `spare_part_inventories`（按工厂建库存） | 15 |
| 人员与工厂授权 | `users` + `user_factories`（主管/工程师/维修/操作工） | 8 |
| 点检/保养任务 | `inspection_tasks` / `maintenance_tasks`（待执行） | 6 / 6 |
| 维修工单 | `repair_orders` + `repair_logs` + `repair_cost_details`（3 张：待派单/维修中/已关闭） | 3 |
| 知识文章 | `knowledge_articles`（焊接气孔、激光挂渣、液压压力） | 3 |
| 技术手册分片 | `manual_documents` + `manual_chunks`（参与混合 RAG） | 1 / 3 |

账号（密码与演示环境一致 `admin123`，首登改密标志已清除）：

- `exc_supervisor` 主管（看本厂驾驶舱）
- `exc_eng_1` 工程师（模板/计划/审核）
- `exc_maint_1` / `exc_maint_2` 维修工
- `exc_op_1`…`exc_op_4` 操作工（下料/焊接/涂装/总装）

## 4. 执行与验证

```bash
# 在部署了 demo 的机器上执行（幂等，重复执行会跳过）
docker compose exec -T postgres psql -U ems -d ems_db \
  -f /path/to/db/seeds/excavator_demo.sql
```

验证：

```sql
select f.name, count(distinct w.id) as workshops,
       (select count(*) from equipment e join workshops w on w.id=e.workshop_id where w.factory_id=f.id) as equipment
from factories f left join workshops w on w.factory_id=f.id
where f.code='FAC-EXC' group by f.id;
```

也可以直接登录 `exc_supervisor`，在驾驶舱选择"挖掘机智能工厂"查看整机台账与任务。

## 5. 资料来源

- Caterpillar 2019 Annual Report, *Manufacturing Smarter, Not Harder*（Victoria 分装线、复杂总装简化）：https://reports.caterpillar.com/ar/executing-our-strategy/lean-manufacturing.php
- Caterpillar Akashi Campus Guide（液压挖掘机全流程厂内制造，含控制阀等核心件）：https://s7d2.scene7.com/is/content/Caterpillar/CM20210121-a87fe-03f55
- Caterpillar, *Robot welding ensures consistent, high-quality welds* / 390F L 结构件内部隔板与超声检查：https://cat.com/en_US/products/new/equipment/excavators/large-excavators/126440.html
- ISSSP, *The Caterpillar Production System*（CPS 三类流程、Lean/Six Sigma）：https://isssp.org/the-caterpillar-production-system
- 卡特彼勒 5 万台移动挖掘机下线报道（3D 平板装配指导）：https://cat.com/en_GB/articles/ci-articles/mobile-excavator-production.html
- 中联重科智慧产业城（下料/焊接/机加/涂装/装配/调试六大环节，61 条智能产线，240+ 机器人）：https://news.iresearch.cn/yx/2023/05/470063.shtml
- 上海市焊接学会《浅谈工程机械中典型焊接技术——以挖掘机结构件生产为例》（铲斗/X架机器人焊接线、AGV/RGV、拼点-预热-焊接-补焊、 automate rate 90%）：http://www.shws.org/Data/View/4035
- Tata Hitachi 制造设施（机器人焊接臂、CNC 加工中心、装配与测试）：https://tatahitachi.co.in/manufacturing-facilities
- 中联重科激光打码追溯（钢板二维码 → 下料/焊接/机加/涂装/装配）：http://en.zoomlion.com/content/ae8b987b348d4c3ca4721b33edae3e87.html

> 说明：Cat 的具体数字（80 工位、3 次质检、2 次主测试等）来自其公开资料，Demo 设备数量与工单数量为演示建模值，不是对任何真实工厂产线的复刻。
