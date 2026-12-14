ALTER TABLE catalogs
 ADD draft_yaml MEDIUMTEXT COMMENT '用户提交的目录草稿原文，保留注释和排版',
 ADD published_yaml MEDIUMTEXT COMMENT '发布时对应的目录原文';
