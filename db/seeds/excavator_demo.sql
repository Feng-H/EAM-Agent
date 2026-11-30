-- Excavator production demo dataset.
--
-- Modelled after the six core stages used in modern excavator smart factories
-- (blanking / welding / machining / painting / final assembly / test) and the
-- Caterpillar Production System ideas referenced in docs/EXCAVATOR_DEMO.md.
--
-- Idempotent: if factory FAC-EXC exists, nothing is inserted.
-- Run: docker compose exec -T postgres psql -U ems -d ems_db -f /path/to/excavator_demo.sql

DO $$
DECLARE
  v_base       bigint;
  v_fac        bigint;
  v_ws         bigint;
  v_admin      bigint;
  v_hash       text;
  v_type       bigint;
  v_tpl        bigint;
  v_plan       bigint;
  r            record;
BEGIN
  IF EXISTS (SELECT 1 FROM factories WHERE code = 'FAC-EXC') THEN
    RAISE NOTICE 'Excavator demo already present; skipping.';
    RETURN;
  END IF;

  SELECT id INTO v_base FROM bases WHERE code = 'BASE-HQ' LIMIT 1;
  IF v_base IS NULL THEN
    INSERT INTO bases(code, name) VALUES ('BASE-HQ', '集团总部基地') RETURNING id INTO v_base;
  END IF;

  SELECT id, password_hash INTO v_admin, v_hash FROM users WHERE username = 'admin' LIMIT 1;

  INSERT INTO factories(base_id, code, name)
  VALUES (v_base, 'FAC-EXC', '挖掘机智能工厂') RETURNING id INTO v_fac;

  -- ---------------------------------------------------------------- workshops
  FOR r IN
    SELECT * FROM (VALUES
      (1, 'WS-EXC-01', '板材下料中心'),
      (2, 'WS-EXC-02', '结构件焊接车间'),
      (3, 'WS-EXC-03', '精加工车间'),
      (4, 'WS-EXC-04', '涂装车间'),
      (5, 'WS-EXC-05', '整机总装车间'),
      (6, 'WS-EXC-06', '调试验收中心')
    ) AS t(seq, code, name) ORDER BY seq
  LOOP
    INSERT INTO workshops(factory_id, code, name)
    VALUES (v_fac, r.code, r.name) RETURNING id INTO v_ws;

    -- one equipment type per workshop stage, populated below from _types
  END LOOP;

  -- ------------------------------------------------------- types / templates
  CREATE TEMP TABLE _types(seq int, name text, ws_seq int, category text) ON COMMIT DROP;
  INSERT INTO _types(seq, name, ws_seq, category) VALUES
    (1,  '激光切割机',        1, '下料设备'),
    (2,  '等离子切割机',      1, '下料设备'),
    (3,  '数控折弯机',        1, '成型设备'),
    (4,  '焊接机器人工作站',  2, '焊接设备'),
    (5,  '焊接变位机',        2, '焊接辅助'),
    (6,  '焊前预热炉',        2, '热处理设备'),
    (7,  '超声波探伤仪',      2, '检测设备'),
    (8,  '龙门加工中心',      3, '机加工设备'),
    (9,  '数控镗铣床',        3, '机加工设备'),
    (10, '涂装前处理线',      4, '涂装设备'),
    (11, '喷涂机器人',        4, '涂装设备'),
    (12, '烘干炉',            4, '涂装设备'),
    (13, '总装输送线',        5, '装配设备'),
    (14, 'AGV 搬运车',        5, '物流设备'),
    (15, '自动拧紧系统',      5, '装配设备'),
    (16, '整机性能测试台',    6, '测试设备'),
    (17, '液压测试台',        6, '测试设备'),
    (18, '淋雨检测房',        6, '测试设备');

  FOR r IN SELECT * FROM _types ORDER BY seq LOOP
    INSERT INTO equipment_types(name, category, description)
    VALUES (r.name, r.category, '挖掘机生产线设备 · ' || r.category)
    RETURNING id INTO v_type;

    INSERT INTO inspection_templates(name, equipment_type_id)
    VALUES (r.name || '日常点检', v_type) RETURNING id INTO v_tpl;

    INSERT INTO inspection_items(template_id, name, method, criteria, sequence_order)
    VALUES
      (v_tpl, '外观与环境', '目视', '无油渍、无异常粉尘，防护罩完好', 1),
      (v_tpl, '关键运行参数', '仪表读取', '压力/温度/电流在设备铭牌范围内', 2),
      (v_tpl, CASE WHEN r.name LIKE '%机器人%' THEN '机器人动作与工装'
                   ELSE '安全装置与执行机构' END, '功能确认', '动作与回转无干涉', 3);

    INSERT INTO maintenance_plans(name, equipment_type_id, cycle_days, flexible_days, work_hours, level, description)
    VALUES (r.name || '月度保养', v_type, 30, 3, 2.0,
            CASE WHEN r.ws_seq IN (1,4,5) THEN 1 ELSE 2 END,
            '按 CPS 质量门要求执行，保养后需复核首件质量')
    RETURNING id INTO v_plan;

    INSERT INTO maintenance_plan_items(plan_id, name, method, criteria, sequence_order)
    VALUES
      (v_plan, '清洁与紧固', '人工', '无积尘、螺栓无松动', 1),
      (v_plan, '润滑与油位', '注油', '油位在标尺范围内', 2),
      (v_plan, '精度/功能复核', '仪表/试运行', '满足工艺卡要求', 3);
  END LOOP;

  -- ---------------------------------------------------------------- equipment
  CREATE TEMP TABLE _equip(seq int, code text, name text, type_seq int, ws_seq int,
                           price numeric, loss numeric, model text) ON COMMIT DROP;
  INSERT INTO _equip(seq, code, name, type_seq, ws_seq, price, loss, model) VALUES
    (1,  'EXC-LC-01', '激光切割机 LC-01', 1, 1, 3200000, 850, 'LC-6012'),
    (2,  'EXC-LC-02', '激光切割机 LC-02', 1, 1, 3200000, 850, 'LC-6012'),
    (3,  'EXC-PC-01', '等离子切割机 PC-01', 2, 1, 980000, 420, 'PC-3000'),
    (4,  'EXC-BD-01', '数控折弯机 BD-01', 3, 1, 1600000, 510, 'BD-400T'),
    (5,  'EXC-BD-02', '数控折弯机 BD-02', 3, 1, 1600000, 510, 'BD-400T'),
    (6,  'EXC-RW-01', '焊接机器人 X架工位', 4, 2, 2100000, 760, 'RW-X-01'),
    (7,  'EXC-RW-02', '焊接机器人 行走梁工位', 4, 2, 2100000, 760, 'RW-X-02'),
    (8,  'EXC-RW-03', '焊接机器人 动臂工位', 4, 2, 1950000, 720, 'RW-B-01'),
    (9,  'EXC-RW-04', '焊接机器人 斗杆工位', 4, 2, 1950000, 720, 'RW-S-01'),
    (10, 'EXC-RW-05', '焊接机器人 铲斗工位', 4, 2, 1750000, 680, 'RW-BK-01'),
    (11, 'EXC-RW-06', '焊接机器人 平台工位', 4, 2, 2050000, 740, 'RW-P-01'),
    (12, 'EXC-PO-01', '焊接变位机 POS-01', 5, 2, 560000, 260, 'POS-2T'),
    (13, 'EXC-PO-02', '焊接变位机 POS-02', 5, 2, 560000, 260, 'POS-2T'),
    (14, 'EXC-PO-03', '焊接变位机 POS-03', 5, 2, 720000, 310, 'POS-5T'),
    (15, 'EXC-FH-01', '焊前预热炉 FH-01', 6, 2, 880000, 350, 'FH-120'),
    (16, 'EXC-UT-01', '超声波探伤仪 UT-01', 7, 2, 430000, 180, 'UT-2000'),
    (17, 'EXC-CN-01', '龙门加工中心 CNC-01', 8, 3, 4600000, 1180, 'CNC-G20'),
    (18, 'EXC-CN-02', '龙门加工中心 CNC-02', 8, 3, 4600000, 1180, 'CNC-G20'),
    (19, 'EXC-BM-01', '数控镗铣床 BM-01', 9, 3, 2800000, 820, 'BM-130'),
    (20, 'EXC-BM-02', '数控镗铣床 BM-02', 9, 3, 2800000, 820, 'BM-130'),
    (21, 'EXC-PT-01', '涂装前处理线 PT-01', 10, 4, 5400000, 1420, 'PT-EXC'),
    (22, 'EXC-SP-01', '喷涂机器人 SP-01', 11, 4, 2400000, 900, 'SP-R7'),
    (23, 'EXC-SP-02', '喷涂机器人 SP-02', 11, 4, 2400000, 900, 'SP-R7'),
    (24, 'EXC-DR-01', '烘干炉 DR-01', 12, 4, 1900000, 690, 'DR-180'),
    (25, 'EXC-AL-01', '总装输送线 AL-01', 13, 5, 6800000, 1650, 'AL-EXC'),
    (26, 'EXC-AG-01', 'AGV 搬运车 AG-01', 14, 5, 380000, 160, 'AGV-1T'),
    (27, 'EXC-AG-02', 'AGV 搬运车 AG-02', 14, 5, 380000, 160, 'AGV-1T'),
    (28, 'EXC-AG-03', 'AGV 搬运车 AG-03', 14, 5, 380000, 160, 'AGV-1T'),
    (29, 'EXC-AG-04', 'AGV 搬运车 AG-04', 14, 5, 380000, 160, 'AGV-1T'),
    (30, 'EXC-TT-01', '自动拧紧系统 TT-01', 15, 5, 1250000, 430, 'TT-8'),
    (31, 'EXC-TT-02', '自动拧紧系统 TT-02', 15, 5, 1250000, 430, 'TT-8'),
    (32, 'EXC-TS-01', '整机性能测试台 TS-01', 16, 6, 3600000, 980, 'TS-EXC'),
    (33, 'EXC-TS-02', '整机性能测试台 TS-02', 16, 6, 3600000, 980, 'TS-EXC'),
    (34, 'EXC-HT-01', '液压测试台 HT-01', 17, 6, 1450000, 520, 'HT-350'),
    (35, 'EXC-RT-01', '淋雨检测房 RT-01', 18, 6, 760000, 290, 'RT-EXC');

  FOR r IN SELECT * FROM _equip ORDER BY seq LOOP
    SELECT id INTO v_ws  FROM workshops     WHERE factory_id = v_fac AND code = 'WS-EXC-' || lpad(r.ws_seq::text, 2, '0');
    SELECT id INTO v_type FROM equipment_types WHERE name = (SELECT name FROM _types WHERE seq = r.type_seq);

    INSERT INTO equipment(code, name, model, spec, status, qr_code, purchase_price,
                          purchase_date, service_life_years, scrap_value, hourly_loss,
                          type_id, workshop_id)
    VALUES (r.code, r.name, r.model, '挖掘机生产线', 'running', r.code, r.price,
            now() - (r.seq % 5 + 1) * interval '180 days', 12, r.price * 0.05, r.loss,
            v_type, v_ws);
  END LOOP;

  -- ------------------------------------------------------------------- users
  INSERT INTO users(username, password_hash, name, role, is_active, approval_status,
                    must_change_password, first_login, factory_id)
  SELECT u.username, v_hash, u.name, u.role, true, 'approved', false, false, v_fac
  FROM (VALUES
    ('exc_supervisor', '演示工厂主管', 'supervisor'),
    ('exc_eng_1',      '工艺工程师',   'engineer'),
    ('exc_maint_1',    '维修工1号',    'maintenance'),
    ('exc_maint_2',    '维修工2号',    'maintenance'),
    ('exc_op_1',       '下料操作工',   'operator'),
    ('exc_op_2',       '焊接操作工',   'operator'),
    ('exc_op_3',       '涂装操作工',   'operator'),
    ('exc_op_4',       '总装操作工',   'operator')
  ) AS u(username, name, role);

  INSERT INTO user_factories(user_id, factory_id)
  SELECT id, v_fac FROM users WHERE username LIKE 'exc_%'
  ON CONFLICT DO NOTHING;

  -- dedicated maintenance worker for the critical welding / test equipment
  UPDATE equipment SET dedicated_maintenance_id = (SELECT id FROM users WHERE username = 'exc_maint_1')
  WHERE qr_code IN ('EXC-RW-01','EXC-RW-03','EXC-TS-01');

  -- ------------------------------------------------------------- spare parts
  CREATE TEMP TABLE _parts(code text, name text, spec text, unit text, safety int, qty int) ON COMMIT DROP;
  INSERT INTO _parts VALUES
    ('EXC-SP-NZ',  '激光切割喷嘴',       '直径 1.5mm',        '件', 20, 60),
    ('EXC-SP-LN',  '激光保护镜片',       'φ38mm',             '片', 12, 30),
    ('EXC-SP-WR',  '焊丝 ER50-6',        'φ1.2mm 15kg/盘',    '盘', 30, 90),
    ('EXC-SP-CT',  '焊枪导电嘴',         'Φ1.2 标准',         '件', 30, 80),
    ('EXC-SP-RD',  '机器人减速机',       'RV-80',             '台', 4, 10),
    ('EXC-SP-BR',  '变位机回转轴承',     '外径 800mm',        '套', 3, 8),
    ('EXC-SP-OIL', '抗磨液压油 HM46',    '200L/桶',           '桶', 10, 24),
    ('EXC-SP-FT',  '液压回油滤芯',       '精度 10μm',         '件', 24, 70),
    ('EXC-SP-PT',  '面漆 工程机械黄',    '20kg/桶',           '桶', 15, 40),
    ('EXC-SP-GN',  '喷枪喷嘴',           '1.3mm',             '件', 15, 45),
    ('EXC-SP-BAT', 'AGV 锂电池',         '48V 100Ah',         '组', 6, 14),
    ('EXC-SP-BLT', '输送线皮带',         '宽 1200mm',         '米', 50, 160),
    ('EXC-SP-SL',  '骨架油封',           'TC 45x65x10',       '件', 40, 120),
    ('EXC-SP-SNS', '压力传感器',         '0-40MPa',           '只', 12, 36),
    ('EXC-SP-BRG', '深沟球轴承 6208',    '标准',              '套', 30, 100);

  FOR r IN SELECT * FROM _parts LOOP
    DECLARE v_part bigint;
    BEGIN
      INSERT INTO spare_parts(code, name, specification, unit, category, safety_stock, factory_id)
      VALUES (r.code, r.name, r.spec, r.unit, '挖掘机生产线', r.safety, v_fac)
      RETURNING id INTO v_part;
      INSERT INTO spare_part_inventories(spare_part_id, factory_id, quantity)
      VALUES (v_part, v_fac, r.qty);
    END;
  END LOOP;

  -- ------------------------------------------------------------ knowledge base
  INSERT INTO knowledge_articles(title, equipment_type_id, fault_phenomenon, cause_analysis,
                                 solution, source_type, tags, created_by)
  SELECT '挖掘机结构件焊接气孔缺陷分析', id,
         '焊缝表面出现密集气孔，UT 探伤不合格',
         '焊丝受潮或坡口清理不彻底，气体保护不良',
         '按 CPS 质量门要求：焊前清理坡口、烘干焊丝、校验气体流量，第一件必须探伤确认',
         'expert_summary', ARRAY['焊接','质量门','UT探伤'], v_admin
  FROM equipment_types WHERE name = '焊接机器人工作站' LIMIT 1;

  INSERT INTO knowledge_articles(title, equipment_type_id, fault_phenomenon, cause_analysis,
                                 solution, source_type, tags, created_by)
  SELECT '激光切割断面挂渣处理', id,
         '切割面下缘挂渣、粗糙度超标',
         '焦点位置偏移或喷嘴磨损导致气压不足',
         '校准焦点、更换喷嘴、按点检表核对辅助气体压力，首件检验后再批量下料',
         'expert_summary', ARRAY['下料','激光切割'], v_admin
  FROM equipment_types WHERE name = '激光切割机' LIMIT 1;

  INSERT INTO knowledge_articles(title, equipment_type_id, fault_phenomenon, cause_analysis,
                                 solution, source_type, tags, created_by)
  SELECT '整机性能台压力建立缓慢', id,
         '液压测试压力上升时间超过工艺卡上限',
         '滤芯堵塞或管路接头渗漏',
         '更换回油滤芯、复紧接头，重测并记录；连续三台合格方可恢复节拍',
         'expert_summary', ARRAY['调试','液压'], v_admin
  FROM equipment_types WHERE name = '整机性能测试台' LIMIT 1;

  -- --------------------------------------------------------------- manual + RAG
  DECLARE v_manual bigint;
  BEGIN
    INSERT INTO manual_documents(title, equipment_type_id)
    SELECT '挖掘机生产工艺与质量控制手册', id FROM equipment_types WHERE name = '焊接机器人工作站' LIMIT 1
    RETURNING id INTO v_manual;

    INSERT INTO manual_chunks(document_id, section_title, content, page_number) VALUES
      (v_manual, '六阶段流程', '下料 → 焊接 → 机加工 → 涂装 → 总装 → 调试。每阶段设置质量门，不合格品不得流入下道工序。', 1),
      (v_manual, '焊接质量门', '关键结构件（X架、动臂、斗杆、铲斗）采用机器人焊接与焊接变位机，焊后按抽检比例进行超声波探伤。', 2),
      (v_manual, '追溯与节拍', '钢板与在制品用二维码/条码绑定批次与工时，AGV/RGV 按节拍配送，实现单件流与混线生产。', 3);
  END;

  -- -------------------------------------------------------------- demo orders
  DECLARE v_eq bigint; v_reporter bigint; v_maint bigint; v_order bigint;
  BEGIN
    SELECT id INTO v_eq FROM equipment WHERE qr_code = 'EXC-RW-03';
    SELECT id INTO v_reporter FROM users WHERE username = 'exc_op_2';
    SELECT id INTO v_maint FROM users WHERE username = 'exc_maint_1';

    INSERT INTO repair_orders(equipment_id, fault_description, fault_code, priority, status,
                              reporter_id, assigned_to, created_at)
    VALUES (v_eq, '动臂工位焊接机器人焊缝出现气孔，UT 抽检不合格', 'WELD-POROSITY', 1,
            'in_progress', v_reporter, v_maint, now() - interval '2 hours')
    RETURNING id INTO v_order;
    INSERT INTO repair_logs(order_id, user_id, action, content, created_at)
    VALUES (v_order, v_reporter, 'created', '点检发现焊缝气孔，自动报修', now() - interval '2 hours'),
           (v_order, v_maint, 'started', '开始维修，更换焊丝并校验气体流量', now() - interval '1 hour');

    SELECT id INTO v_eq FROM equipment WHERE qr_code = 'EXC-LC-01';
    INSERT INTO repair_orders(equipment_id, fault_description, fault_code, priority, status,
                              reporter_id, created_at)
    VALUES (v_eq, '激光切割机切割断面挂渣，首件检验不合格', 'CUT-SLAG', 2,
            'pending', v_reporter, now() - interval '30 minutes');

    SELECT id INTO v_eq FROM equipment WHERE qr_code = 'EXC-TS-01';
    INSERT INTO repair_orders(equipment_id, fault_description, fault_code, priority, status,
                              reporter_id, assigned_to, solution,
                              created_at, started_at, completed_at, closed_at)
    VALUES (v_eq, '性能测试台压力建立缓慢', 'HYD-PRESSURE', 2, 'closed',
            v_reporter, v_maint, '更换液压回油滤芯并复紧管路接头，连续三台测试合格',
            now() - interval '3 days', now() - interval '3 days' + interval '30 minutes',
            now() - interval '3 days' + interval '3 hours', now() - interval '3 days' + interval '3 hours')
    RETURNING id INTO v_order;
    INSERT INTO repair_cost_details(order_id, actual_hours, spare_part_cost, labor_cost, currency)
    VALUES (v_order, 2.5, 860, 1200, 'CNY');
  END;

  -- ------------------------------------------------------ inspection / PM tasks
  INSERT INTO inspection_tasks(equipment_id, template_id, assigned_to, scheduled_date, status)
  SELECT e.id, t.id, u.id, now()::date + (s.n || ' days')::interval, 'pending'
  FROM (VALUES
    (1, 'EXC-LC-01', 'exc_op_1'),
    (2, 'EXC-RW-01', 'exc_op_2'),
    (3, 'EXC-BM-01', 'exc_op_2'),
    (4, 'EXC-SP-01', 'exc_op_3'),
    (5, 'EXC-AL-01', 'exc_op_4'),
    (6, 'EXC-TS-01', 'exc_op_4')
  ) AS s(n, code, username)
  JOIN equipment e ON e.qr_code = s.code
  JOIN equipment_types et ON et.id = e.type_id
  JOIN inspection_templates t ON t.equipment_type_id = et.id
  JOIN users u ON u.username = s.username;

  INSERT INTO maintenance_tasks(equipment_id, plan_id, assigned_to, scheduled_date, due_date, status)
  SELECT e.id, p.id,
         CASE WHEN p.level = 1 THEN (SELECT id FROM users WHERE username='exc_op_1')
              ELSE (SELECT id FROM users WHERE username='exc_maint_2') END,
         to_char(now()::date + (s.n || ' days')::interval, 'YYYY-MM-DD'),
         to_char(now()::date + ((s.n + 3) || ' days')::interval, 'YYYY-MM-DD'),
         'pending'
  FROM (VALUES
    (1, 'EXC-LC-02'), (2, 'EXC-RW-02'), (3, 'EXC-CN-01'),
    (4, 'EXC-PT-01'), (5, 'EXC-AL-01'), (6, 'EXC-HT-01')
  ) AS s(n, code)
  JOIN equipment e ON e.qr_code = s.code
  JOIN equipment_types et ON et.id = e.type_id
  JOIN maintenance_plans p ON p.equipment_type_id = et.id;

  RAISE NOTICE 'Excavator demo seeded: factory %, workshops 6, equipment 35, parts 15', v_fac;
END $$;

-- Floor-plan coordinates for the production layout board.
-- Idempotent and safe to run on an already seeded demo.
UPDATE equipment e
SET position_x = 60 + ((p.rn - 1) % 5) * 150,
    position_y = 60 + ((p.rn - 1) / 5) * 110
FROM (
  SELECT id, row_number() OVER (PARTITION BY workshop_id ORDER BY code) AS rn
  FROM equipment WHERE qr_code LIKE 'EXC-%'
) p
WHERE e.id = p.id;

-- A few non-running devices so the layout board visibly exercises status colours.
UPDATE equipment SET status = 'maintenance' WHERE qr_code = 'EXC-RW-03';
UPDATE equipment SET status = 'stopped' WHERE qr_code = 'EXC-LC-01';
UPDATE equipment SET status = 'scrapped' WHERE qr_code = 'EXC-AG-04';
