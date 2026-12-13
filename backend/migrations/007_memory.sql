CREATE TABLE preferences (
 tenant_id CHAR(36) NOT NULL COMMENT '工作区',
 account_id CHAR(36) NOT NULL COMMENT '所属账号',
 dataset_id CHAR(36) NOT NULL COMMENT '适用数据集',
 name VARCHAR(20) NOT NULL COMMENT '筛选维度',
 value VARCHAR(180) NOT NULL COMMENT '默认筛选值',
 updated_at DATETIME(6) DEFAULT CURRENT_TIMESTAMP(6) COMMENT '最近修改时间',
 PRIMARY KEY(tenant_id,account_id,dataset_id,name)
) COMMENT='跨会话问数设置';
CREATE TABLE feedback (
 run_id CHAR(36) PRIMARY KEY COMMENT '回答编号',
 rating TINYINT NOT NULL COMMENT '1 有帮助，-1 需要改进',
 reason VARCHAR(1000) NOT NULL COMMENT '评价说明'
) COMMENT='回答评价';
