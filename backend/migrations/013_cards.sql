CREATE TABLE cards(
 id CHAR(36) PRIMARY KEY COMMENT '卡片编号',
 tenant_id CHAR(36) NOT NULL COMMENT '共享工作区',
 account_id CHAR(36) NOT NULL COMMENT '创建者',
 dataset_id CHAR(36) COMMENT '问数数据集',
 board VARCHAR(160) NOT NULL COMMENT '看板名称',
 title VARCHAR(160) NOT NULL COMMENT '卡片标题',
 chart VARCHAR(20) NOT NULL COMMENT '展示方式',
 shared BOOLEAN NOT NULL COMMENT '工作区共享',
 position BIGINT AUTO_INCREMENT UNIQUE COMMENT '展示顺序',
 statements JSON NOT NULL COMMENT '刷新时按查看者权限执行的只读查询',
 campaign VARCHAR(60) COMMENT '公开活动编号',
 version INT NOT NULL COMMENT '保存时的指标目录版本',
 INDEX(tenant_id,account_id)
) COMMENT='看板卡片';
