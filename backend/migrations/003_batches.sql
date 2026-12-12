CREATE TABLE batches (
 id CHAR(36) PRIMARY KEY COMMENT '导入批次',
 dataset_id CHAR(36) NOT NULL COMMENT '所属数据集',
 status VARCHAR(20) NOT NULL COMMENT '排队、执行、发布或失败状态',
 row_count BIGINT COMMENT '导入交易行数',
 data_at DATE COMMENT '最晚交易日期',
 source_name VARCHAR(160) NOT NULL COMMENT '来源文件',
 error VARCHAR(512) COMMENT '导入错误',
 created_at DATETIME(6) DEFAULT CURRENT_TIMESTAMP(6) COMMENT '创建时间',
 INDEX(dataset_id,created_at)
) COMMENT='数据发布记录';
