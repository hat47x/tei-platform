-- 一つの規程（regulation_id）に属する例外の行を、評価用の事実と一緒に読む。
--
-- as_of・scope_ref・subject_kind・org_unit は評価の入力であり、保存された
-- 記録ではない。このSQLは事実を読むだけで、義務が掛かるか・例外が覆うかは
-- 決めない。判断は Workspace の決定表が行う。
--
-- 承認の事実と期間の事実は、ここでは計算しない。決定表の derives が名指す規則が、
-- この行の値から導く。読めない事実は NULL として返し、決定表には undecided を渡す。
-- 申請者・承認者・承認roleの空文字は、記録の読み方と同じく「値が無い」に揃える。
SELECT
    e.exception_id,
    e.clause_id,
    e.scope_ref,
    e.valid_from,
    e.valid_to,
    e.approved_on,
    e.revoked_on,
    NULLIF(e.requested_by, '') AS requested_by,
    NULLIF(e.approved_by, '') AS approved_by,
    NULLIF(e.approver_role, '') AS approver_role,
    -- 条項に結び付く統制が要求する役割。候補が無ければ NULL になる。
    -- 行レベル保護で候補が隠れうる間は、見えている一件が唯一の候補だと言えない。
    -- そのときも NULL にする。候補の表を結合に足したら、この条件にも足す。
    CASE WHEN row_security_active('public.governance_policies')
           OR row_security_active('public.governance_controls')
         THEN NULL
         ELSE ctl.approval_role
    END AS required_role,
    CAST(:as_of AS date) AS evaluated_on,
    (e.scope_ref = :scope_ref) AS exception_scope_matches,
    (c.target_kind = :subject_kind) AS subject_kind_matches,
    (c.org_unit = '*' OR c.org_unit = :org_unit) AS org_unit_matches,
    CASE WHEN r.effective_from IS NULL THEN NULL
         ELSE (r.effective_from <= CAST(:as_of AS date)
               AND (r.effective_to IS NULL OR CAST(:as_of AS date) <= r.effective_to))
    END AS regulation_in_period
FROM public.governance_exceptions e
JOIN public.governance_clauses c ON c.clause_id = e.clause_id
JOIN public.governance_regulations r ON r.regulation_id = e.regulation_id
-- Keep an exception even when there is no candidate control. Join the
-- policy/control pairs first, so a policy without controls cannot manufacture
-- an extra row when another policy does have a control. Multiple actual
-- controls still reach the existing duplicate-key refusal.
LEFT JOIN (
    public.governance_policies p
    JOIN public.governance_controls ctl ON ctl.policy_id = p.policy_id
) ON p.clause_id = e.clause_id
WHERE e.regulation_id = :regulation_id
ORDER BY e.exception_id
