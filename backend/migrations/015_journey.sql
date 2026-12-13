CREATE TABLE journey_lines (
 business_date DATE NOT NULL COMMENT '交易日期',
 basket VARCHAR(60) NOT NULL COMMENT '购物篮编号',
 sku VARCHAR(60) NOT NULL COMMENT '商品编号',
 product VARCHAR(255) NOT NULL COMMENT '商品类别',
 quantity BIGINT NOT NULL COMMENT '购买数量',
 revenue DECIMAL(16,2) NOT NULL COMMENT '实付金额',
 discount DECIMAL(16,2) NOT NULL COMMENT '优惠券折扣',
 campaign VARCHAR(60) COMMENT '唯一匹配的核销活动编号',
 PRIMARY KEY (business_date,basket,sku)
) COMMENT='Complete Journey 公开交易明细';
CREATE TABLE campaign_sales (
 campaign VARCHAR(60) NOT NULL COMMENT '活动编号',
 business_date DATE NOT NULL COMMENT '交易日',
 basket VARCHAR(60) NOT NULL COMMENT '购物篮编号',
 sku VARCHAR(60) NOT NULL COMMENT '商品编号',
 product VARCHAR(255) NOT NULL COMMENT '商品类别',
 quantity BIGINT NOT NULL COMMENT '购买数量',
 revenue DECIMAL(16,2) NOT NULL COMMENT '实付金额',
 redeemed BOOLEAN NOT NULL COMMENT '是否唯一匹配该活动核销',
 PRIMARY KEY (campaign,business_date,basket,sku)
) COMMENT='活动有效期内可用券商品交易';
CREATE TABLE campaign_audiences (
 campaign VARCHAR(60) NOT NULL COMMENT '活动编号',
 received BOOLEAN NOT NULL COMMENT '是否收到活动',
 campaign_type VARCHAR(60) NOT NULL COMMENT '活动类型',
 starts_on DATE NOT NULL COMMENT '开始日期',
 ends_on DATE NOT NULL COMMENT '结束日期',
 households INT NOT NULL COMMENT '家庭数',
 purchasing_households INT NOT NULL COMMENT '购买家庭数',
 orders INT NOT NULL COMMENT '购物篮数',
 units BIGINT NOT NULL COMMENT '销量',
 revenue DECIMAL(16,2) NOT NULL COMMENT '实付金额',
 PRIMARY KEY (campaign,received)
) COMMENT='营销活动受众统计';
GRANT SELECT ON forgedata.journey_lines TO 'reader'@'%';
GRANT SELECT ON forgedata.campaign_sales TO 'reader'@'%';
GRANT SELECT ON forgedata.campaign_audiences TO 'reader'@'%';
