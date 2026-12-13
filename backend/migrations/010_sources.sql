CREATE TABLE candidates (
 id CHAR(36) PRIMARY KEY COMMENT '候选指标编号',
 dataset_id CHAR(36) NOT NULL COMMENT '数据集',
 name VARCHAR(160) NOT NULL COMMENT '指标名称',
 source VARCHAR(100) NOT NULL COMMENT '查询来源',
 unit VARCHAR(64) NOT NULL COMMENT '计量单位',
 definition TEXT NOT NULL COMMENT '业务口径',
 sql_text TEXT NOT NULL COMMENT '审核语句',
 state VARCHAR(20) DEFAULT 'pending' COMMENT '审核与启用状态',
 INDEX(dataset_id,state)
) COMMENT='数据开发指标';
ALTER TABLE jobs ADD outputs JSON COMMENT '上线时的字段名称与类型';
ALTER TABLE attempts ADD batch_id CHAR(36) COMMENT '任务计算使用的数据批次';
