import sys,subprocess
def sub(p,a,b):
    s=open(p,encoding='utf-8',newline='').read(); assert s.count(a)==1,(p,a,s.count(a)); open(p,'w',encoding='utf-8',newline='').write(s.replace(a,b))
I='internal/command/invoke.go'; P='internal/command/postgres_store.go'
M={
'explicit READ COMMITTED lost when the permission is confirmed':lambda:sub(P,'unitOfWork = begin(markRefusal','unitOfWork = e.Store.UnitOfWork(markRefusal'),
'a separate Saver silently skips the permission check':lambda:sub(P,'(len(e.ScopeValues) != 0 || e.ConfirmInTransaction != nil) &&','len(e.ScopeValues) != 0 &&'),
'ConfigError answered as a retryable failure':lambda:sub(I,'errors.As(err, &config) && !EffectMayBeUnknown(err)','false && errors.As(err, &config)'),
'ConfigError after an unknown effect answered as a refusal':lambda:sub(I,'errors.As(err, &config) && !EffectMayBeUnknown(err)','errors.As(err, &config)'),
'any Executor is trusted to have written nothing':lambda:sub(I,'''		return true
	}
	return false
}

// saveRefusalCode''','''		return true
	}
	return true
}

// saveRefusalCode'''),
'isolation refusal not mapped':lambda:sub(I,'''	case errors.Is(err, saveunit.ErrIsolationPrerequisite):
		return "COMMAND_TRANSACTION_BEGIN_FAILED"
''',''),
}
own='go test -count=1 -p 1 -v ./internal/command ./reference/web-composition/go-host; go test -count=1 -v -run "PerTarget|TestTheDetailGuardAndThePermissionCheckShareOneSave|DetailGuard|HostEffect" ./tools/reference-first-web-target'
mine='go test -count=1 -v -run "^TestReview03(What|Every|Wrapped)" ./tools/reference-first-web-target'
bad=0
for name,f in [('unchanged',lambda:None)]+list(M.items()):
    f()
    for who,cmd in (('repository tests',own),('review tests',mine)):
        r=subprocess.run(cmd,shell=True,capture_output=True,text=True); o=r.stdout+r.stderr
        failed=[l.strip()[:150] for l in o.split('\n') if l.strip().startswith('--- FAIL')]
        built='build failed' in o
        print(f'MUTANT {name} | {who} | pass={o.count("--- PASS")} fail={len(failed)} build-failed={built}',flush=True)
        for l in failed[:8]: print('    ',l)
        if name=='unchanged' and (failed or built): print(o[-3000:]); bad=1
    subprocess.run(['git','checkout','-q','--','internal'],check=True)
sys.exit(bad)
