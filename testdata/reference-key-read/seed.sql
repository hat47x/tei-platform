-- 合成データのみ。何度実行しても同じ状態になる。
DROP TABLE IF EXISTS public.members, public.copies, public.loans, public.loan_items;
CREATE TABLE public.members (
  member_id varchar PRIMARY KEY,
  card_code varchar NOT NULL CONSTRAINT members_card_code_key UNIQUE,
  phone_code varchar NOT NULL,
  display_name varchar NOT NULL,
  memo varchar
);
CREATE TABLE public.copies (
  branch_code varchar NOT NULL,
  copy_no bigint NOT NULL,
  title varchar NOT NULL,
  PRIMARY KEY (branch_code, copy_no)
);
CREATE TABLE public.loans (
  loan_id varchar PRIMARY KEY,
  member_id varchar NOT NULL,
  card_code varchar NOT NULL,
  phone_code varchar NOT NULL,
  copy_branch varchar NOT NULL,
  copy_no bigint NOT NULL
);
CREATE TABLE public.loan_items (
  item_id varchar PRIMARY KEY,
  loan_id varchar NOT NULL,
  item_label varchar NOT NULL,
  quantity bigint NOT NULL
);
INSERT INTO public.members VALUES
  ('m-001','card-a','ph-1','Sato Hanako','MEMO-ALPHA'),
  ('m-002','card-b','ph-2','Sato Hanako','MEMO-BRAVO'),
  ('m-003','card-c','ph-3','Ito Ken','MEMO-CHARLIE'),
  ('m-005','card-e','ph-5','Abe Yui',NULL),
  ('m-006','card-f','ph-6','Ueda Jun','');
INSERT INTO public.copies VALUES
  ('br-east',1,'TITLE-EAST-ONE'),
  ('br-east',2,'TITLE-EAST-TWO'),
  ('br-west',1,'TITLE-WEST-ONE');
INSERT INTO public.loans VALUES ('loan-1','m-001','card-a','ph-1','br-east',1);
INSERT INTO public.loan_items VALUES
  ('item-1','loan-1','LABEL-FIRST',1),
  ('item-2','loan-1','LABEL-SECOND',2);
