import json,re
p='tools/repository-ci-selection/testdata/ci-selection-catalog.json'
s=open(p,encoding='utf-8',newline='').read(); c=json.loads(s)
new=["TestCompareHistoryRejectsUnknownWithMatchingChecksum","TestHistoryFilteredByRowSecurityIsUnestablishedOnRealPostgreSQL","TestHistoryRowSecurityEnabledBeforeTheRowReadIsRefusedOnRealPostgreSQL","TestHistoryRowWithUnknownStateIsRefusedOnRealPostgreSQL"]
want={"TestAnInstructionStepAppliesAlongsideSchema","TestApplyDataStepsBackfillsAndVerifiesRealRows","TestApplyDataStepsStopsOnRealExecutionError","TestApplyDataStepsVerifyFailureOnRealRows","TestDeclaredApplyBoundaryEnforcesDriftAndConsent","TestDeclaredCommitReplyLost","TestDeclaredWrongDatabase","TestReverseEngineeringReadsRealPostgresColumns"}
hit=[x for x in c['selections'] if x['workflow']=='tei-postgres-unrun-suites-ci.yml' and want<=set(x['tests']) and x['pattern'].startswith('^TestDeclaredApplyBoundaryEnforcesDriftAndConsent$')]
print('count selections matched',len(hit))
assert len(hit)==1,[x['tests'] for x in hit]
hit[0]['tests']=sorted(hit[0]['tests']+new)
r=c['requiredByWorkflow']['tei-postgres-unrun-suites-ci.yml']; c['requiredByWorkflow']['tei-postgres-unrun-suites-ci.yml']=sorted(set(r+new))
print('count required',len(r),'->',len(set(r+new)))
open(p,'w',encoding='utf-8',newline='\n').write(json.dumps(c,ensure_ascii=False,indent=2)+'\n')
