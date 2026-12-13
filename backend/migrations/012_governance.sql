ALTER TABLE assignments ADD fields JSON COMMENT '分配时的字段基准';
CREATE TABLE recoveries(
 id CHAR(36) PRIMARY KEY COMMENT '重跑申请编号',
 dataset_id CHAR(36) NOT NULL COMMENT '数据集',
 batch_id CHAR(36) NOT NULL COMMENT '失败的导入批次',
 reason TEXT NOT NULL COMMENT '失败原因与修复措施',
 status VARCHAR(20) DEFAULT 'pending' COMMENT '审批状态',
 replacement CHAR(36) COMMENT '新批次',
 reviewer CHAR(36) COMMENT '审核人'
) COMMENT='数据导入重跑审批';
