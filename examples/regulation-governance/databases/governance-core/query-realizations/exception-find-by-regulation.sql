-- 一つの規程（regulation_id）に属する例外の行を、評価用の事実と一緒に読む。
--
-- as_of・scope_ref・subject_kind・org_unit は評価の入力であり、保存された
-- 記録ではない。このSQLは事実を読むだけで、義務が掛かるか・例外が覆うかは
-- 決めない。判断は Workspace の決定表が行う。
--
-- 読めない事実は NULL として返し、決定表には undecided を渡す。
-- 申請者・承認者の取得済みNULL/空文字は、当該業務の存在条件を満たさない。
SELECT
    e.exception_id,
    e.clause_id,
    e.scope_ref,
    e.valid_from,
    e.valid_to,
    e.approved_on,
    e.revoked_on,
    e.requested_by,
    e.approved_by,
    e.approver_role,
    (e.approved_on IS NOT NULL
     AND NULLIF(e.approved_by, '') IS NOT NULL
     AND NULLIF(e.requested_by, '') IS NOT NULL
     AND e.approved_by <> e.requested_by
     AND e.approver_role IS NOT NULL
     AND ctl.approval_role = e.approver_role
     AND e.valid_from IS NOT NULL
     AND e.approved_on <= e.valid_from
     AND (e.revoked_on IS NULL
          OR (e.revoked_on >= e.approved_on AND e.revoked_on > CAST(:as_of AS date)))
     AND e.approved_on <= CAST(:as_of AS date)) AS exception_granted,
    -- The two declared date rules form a conjunction. A known false
    -- boundary refutes the period even when the other boundary is NULL.
    (e.valid_from <= CAST(:as_of AS date)
     AND CAST(:as_of AS date) <= e.valid_to) AS exception_in_period,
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
