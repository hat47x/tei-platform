\set VERBOSITY sqlstate
create table a(c int8); insert into a values(3000000000); alter table a alter c type int4;
create table b(c varchar(10)); insert into b values('abcd'); alter table b alter c type varchar(3);
create table d(c numeric(10,4) unique); insert into d values(1.001),(1.002); alter table d alter c type numeric(10,2);
create table e(c int4); insert into e values(null); alter table e alter c type int8; alter table e alter c set not null;
create table f(c text); insert into f values('x'); alter table f alter c type int4;
create table g(c varchar(7) primary key); insert into g values('AB'),('AB '); alter table g alter c type char(7);
create table h(c int4 check (c>0)); insert into h values(1); alter table h alter c type numeric(3,1); select 'check ok';
