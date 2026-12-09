INSERT INTO public.governance_regulations (regulation_id, title, version, effective_from, effective_to) VALUES
    ('REG-SALES-01', '受注業務規程', '2', '2026-04-01', '2027-03-31'),
    ('REG-OPS-02', '倉庫運用規程', '1', '2026-01-01', NULL);

INSERT INTO public.governance_clauses (clause_id, regulation_id, clause_no, obligation_class, target_kind, org_unit) VALUES
    ('CLAUSE-SALES-3.2', 'REG-SALES-01', '3.2', 'approval-before-effect', 'operation', 'sales'),
    ('CLAUSE-SALES-4.1', 'REG-SALES-01', '4.1', 'retain-evidence', 'data', '*'),
    ('CLAUSE-OPS-1.1', 'REG-OPS-02', '1.1', 'pick-scan', 'operation', 'warehouse');

INSERT INTO public.governance_policies (policy_id, clause_id, statement, enforcement) VALUES
    ('POL-SALES-APPROVAL', 'CLAUSE-SALES-3.2', '受注確定の前に承認を受ける', 'blocking'),
    ('POL-SALES-RETAIN', 'CLAUSE-SALES-4.1', '証跡を七年間保存する', 'detective'),
    ('POL-OPS-PICK', 'CLAUSE-OPS-1.1', '棚出しは読み取り後に確定する', 'blocking');

INSERT INTO public.governance_controls (control_id, policy_id, control_kind, evidence_class, approval_role) VALUES
    ('CTRL-APPROVAL-10K', 'POL-SALES-APPROVAL', 'preventive', 'blocking-approval', 'sales-manager'),
    ('CTRL-RETAIN', 'POL-SALES-RETAIN', 'detective', 'retention-record', 'compliance-officer'),
    ('CTRL-OPS-SCAN', 'POL-OPS-PICK', 'preventive', 'scan-event', 'ops-manager');

INSERT INTO public.governance_exceptions
    (exception_id, clause_id, regulation_id, scope_ref, valid_from, valid_to, approved_on, revoked_on, requested_by, approved_by, approver_role) VALUES
    ('EXC-ACTIVE', 'CLAUSE-SALES-3.2', 'REG-SALES-01', 'sales.order.submit', '2026-10-01', '2026-12-31', '2026-09-20', NULL, 'sato', 'tanaka', 'sales-manager'),
    ('EXC-EXPIRED', 'CLAUSE-SALES-3.2', 'REG-SALES-01', 'sales.order.submit', '2026-04-01', '2026-06-30', '2026-03-15', NULL, 'sato', 'tanaka', 'sales-manager'),
    ('EXC-SOD', 'CLAUSE-SALES-3.2', 'REG-SALES-01', 'sales.order.submit', '2026-10-01', '2026-12-31', '2026-09-20', NULL, 'sato', 'sato', 'sales-manager'),
    ('EXC-REVOKED', 'CLAUSE-SALES-3.2', 'REG-SALES-01', 'sales.order.submit', '2026-10-01', '2026-12-31', '2026-09-20', '2026-11-01', 'sato', 'tanaka', 'sales-manager'),
    ('EXC-SCOPE', 'CLAUSE-SALES-3.2', 'REG-SALES-01', 'warehouse.pick', '2026-10-01', '2026-12-31', '2026-09-20', NULL, 'sato', 'tanaka', 'sales-manager'),
    ('EXC-UNBOUNDED', 'CLAUSE-SALES-3.2', 'REG-SALES-01', 'sales.order.submit', '2026-10-01', NULL, '2026-09-20', NULL, 'sato', 'tanaka', 'sales-manager'),
    ('EXC-ROLE', 'CLAUSE-SALES-3.2', 'REG-SALES-01', 'sales.order.submit', '2026-10-01', '2026-12-31', '2026-09-20', NULL, 'sato', 'tanaka', 'sales-clerk'),
    ('EXC-FUTURE', 'CLAUSE-SALES-3.2', 'REG-SALES-01', 'sales.order.submit', '2027-01-01', '2027-03-31', '2027-01-01', NULL, 'sato', 'tanaka', 'sales-manager'),
    ('EXC-NO-APPROVAL', 'CLAUSE-SALES-3.2', 'REG-SALES-01', 'sales.order.submit', '2026-10-01', '2026-12-31', NULL, NULL, 'sato', 'tanaka', 'sales-manager'),
    ('EXC-NO-APPROVER', 'CLAUSE-SALES-3.2', 'REG-SALES-01', 'sales.order.submit', '2026-10-01', '2026-12-31', '2026-09-20', NULL, 'sato', NULL, 'sales-manager'),
    ('EXC-REVERSED', 'CLAUSE-SALES-3.2', 'REG-SALES-01', 'sales.order.submit', '2026-12-01', '2026-10-01', '2026-09-20', NULL, 'sato', 'tanaka', 'sales-manager'),
    ('EXC-LATE', 'CLAUSE-SALES-3.2', 'REG-SALES-01', 'sales.order.submit', '2026-10-01', '2026-12-31', '2026-10-02', NULL, 'sato', 'tanaka', 'sales-manager'),
    ('EXC-REVOKE-EARLY', 'CLAUSE-SALES-3.2', 'REG-SALES-01', 'sales.order.submit', '2026-10-01', '2026-12-31', '2026-03-15', '2026-03-01', 'sato', 'tanaka', 'sales-manager'),
    ('EXC-OPS', 'CLAUSE-OPS-1.1', 'REG-OPS-02', 'warehouse.pick', '2026-10-01', '2026-12-31', '2026-09-20', NULL, 'sato', 'tanaka', 'ops-manager'),
    ('EXC-RETAIN', 'CLAUSE-SALES-4.1', 'REG-SALES-01', 'governance.exception', '2026-10-01', '2026-12-31', '2026-09-20', NULL, 'sato', 'tanaka', 'compliance-officer');
