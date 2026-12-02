"""Recompute Phase 3 comparison tables and figures from archived JSONL."""
from collections import Counter, defaultdict
from datetime import datetime
from pathlib import Path
from statistics import median
import csv
import gzip
import json
import math
import re

import matplotlib
matplotlib.use('Agg')
import matplotlib.pyplot as plt

def records(path):
    stream = path.open() if path.exists() else gzip.open(str(path)+'.gz','rt')
    with stream as file:
        return [json.loads(line) for line in file]

def write_csv(path, rows):
    with path.open('w',newline='') as file:
        writer=csv.DictWriter(file,fieldnames=list(rows[0]))
        writer.writeheader()
        writer.writerows(rows)

def table(path, header, rows):
    lines=[header,['---']*len(header),*rows]
    path.write_text(''.join('| '+' | '.join(map(str,r))+' |\n' for r in lines))

def seconds(start,end):
    return (datetime.fromisoformat(end)-datetime.fromisoformat(start)).total_seconds()

def quantile(samples,q):
    if not samples:
        return None
    return sorted(samples)[math.ceil(q*len(samples))-1]

GOLEM=Path(__file__).resolve().parent

def task_metrics(tasks):
    starts=[seconds(t['Submission'],t['Starts'][0]) for t in tasks if t['Starts']]
    ends=[seconds(t['Submission'],t['Completions'][0]) for t in tasks if t['Completions'] and t['Status']=='COMPLETED']
    return dict(offered=len(tasks),observed_start=len(starts),completed=len(ends),
                start_p50_s=quantile(starts,.5),start_p95_s=quantile(starts,.95),
                completion_p50_s=quantile(ends,.5),completion_p95_s=quantile(ends,.95))

def golem():
    previous=GOLEM.parent/'phase2/results/events.jsonl'
    baseline=records(previous)
    current=records(GOLEM/'burst/events.jsonl')
    summary=[]
    failures=[]
    recovery=records(GOLEM/'recovery/events.jsonl')
    for label,events in [('phase2',baseline),('phase3',current),('phase3-extended',recovery)]:
        groups=defaultdict(list)
        for run in events:
            if 'trial' in run and run['repeat']>0:
                groups[run['workers']].append(run)
            if 'failure_trial' in run:
                victim,control=run['tasks']
                starts=victim['Starts'] or []
                finishes=victim['Completions'] or []
                failures.append(dict(version=label,trial=run['failure_trial'],status=victim['Status'],
                                     observation_s=run['observation_s'],
                                     attempt_starts=len(starts),observed_retries=max(0,len(starts)-1),
                                     kill_to_retry_s=seconds(run['kill_confirmed'],starts[1]) if len(starts)>1 else None,
                                     kill_to_completion_s=seconds(run['kill_confirmed'],finishes[0]) if finishes else None,
                                     control_completed=control['Status']=='COMPLETED'))
        if label=='phase3-extended':
            continue
        assert sorted(groups)==[1,2,4,8,16]
        for worker,runs in sorted(groups.items()):
            assert len(runs)==5
            tasks=[t for run in runs for t in run['tasks']]
            completion_rates=[r['completed']/r['elapsed_s'] for r in runs]
            worker_counts=[len({p for t in r['tasks'] for p in (t['StartProcesses'] or [])}) for r in runs]
            summary.append(dict(version=label,workers=worker,trials=len(runs),
                                median_rate=median(completion_rates),min_rate=min(completion_rates),max_rate=max(completion_rates),
                                min_active_workers=min(worker_counts),max_active_workers=max(worker_counts),**task_metrics(tasks)))
    write_csv(GOLEM/'burst-comparison.csv',summary)
    write_csv(GOLEM/'worker-termination.csv',failures)
    assert len(failures)==9
    table(GOLEM/'burst-comparison.md',['Phase','Workers','Completed / offered','Median completed/s','Worker start p50/p95 (s)','Completion p50/p95 (s)'],
          [[r['version'],r['workers'],f"{r['completed']} / {r['offered']}",f"{r['median_rate']:.3f}",
            f"{r['start_p50_s']:.3f} / {r['start_p95_s']:.3f}",
            f"{r['completion_p50_s']:.3f} / {r['completion_p95_s']:.3f}"] for r in summary])
    sust=records(GOLEM/'sustained/events.jsonl')
    groups=defaultdict(list)
    for run in sust:
        if 'sustained' in run:
            groups[(run['execution_ms'],run['workers'])].append(run)
    steady=[]
    assert len(groups)==6
    for (runtime,workers),runs in sorted(groups.items()):
        assert len(runs)==3
        steady.append(dict(execution_ms=runtime,workers=workers,trials=len(runs),
                           target_per_s=runs[0]['offered_target_per_s'],
                           median_completed_per_window_second=median(r['window_completed']/r['window_s'] for r in runs),
                           **task_metrics([t for r in runs for t in r['tasks']])))
    write_csv(GOLEM/'sustained-summary.csv',steady)
    table(GOLEM/'sustained-summary.md',['Task timer (ms)','Workers','Target arrivals/s','Median window completions/s','Completed / observed arrivals after drain','Completion p95 (s)'],
          [[r['execution_ms'],r['workers'],f"{r['target_per_s']:.2f}",f"{r['median_completed_per_window_second']:.2f}",
            f"{r['completed']} / {r['offered']}",f"{r['completion_p95_s']:.3f}"] for r in steady])
    duplicates=[]
    for name,events in [('burst',current),('sustained',sust),('recovery',recovery)]:
        starts=Counter()
        for e in events:
            if 'worker_or_coordinator_log' not in e: continue
            match=re.search(r'Received Task: ([0-9a-f-]+).*attempt: (\d+)\)',e['worker_or_coordinator_log']['Line'])
            if match:
                starts[match.groups()] += 1
        duplicates.append(dict(suite=name,attempt_starts=starts.total(),logical_tasks=len({key[0] for key in starts}),
                               same_attempt_repeat_starts=sum(n-1 for n in starts.values())))
    write_csv(GOLEM/'duplicate-observations.csv',duplicates)
    fig,ax=plt.subplots(figsize=(10,5),layout='constrained')
    ax.axvline(17,linestyle=':',color='#666',label='Matched cutoff')
    for i,r in enumerate(failures):
        ax.hlines(i,0,r['observation_s'],color='#adb8bf')
        if r['kill_to_retry_s'] is not None:
            ax.scatter(r['kill_to_retry_s'],i,c='#cf7021',marker='^',label='Retry execution started' if not any(x['kill_to_retry_s'] is not None for x in failures[:i]) else None)
        if r['kill_to_completion_s'] is not None:
            ax.scatter(r['kill_to_completion_s'],i,c='#27785c',marker='D',label='Interrupted task completed' if not any(x['kill_to_completion_s'] is not None for x in failures[:i]) else None)
    ax.set(xlabel='Seconds after worker termination',yticks=range(len(failures)),
           yticklabels=[f"{r['version']} / {r['trial']}" for r in failures],title='Worker termination · interrupted task milestones')
    ax.legend()
    fig.savefig(GOLEM/'worker-recovery.png',dpi=160)
    plt.close(fig)
    fig,axes=plt.subplots(1,3,figsize=(13,4),layout='constrained')
    for label in ('phase2','phase3'):
        by=[r for r in summary if r['version']==label]
        count=[r['workers'] for r in by]
        rates=[r['median_rate'] for r in by]
        axes[0].errorbar(count,rates,yerr=[[y-r['min_rate'] for y,r in zip(rates,by)],[r['max_rate']-y for y,r in zip(rates,by)]],
                         fmt='o-',capsize=3,label=label)
        axes[1].plot(count,[100*r['completed']/r['offered'] for r in by],'o-',label=label)
        axes[2].plot(count,[r['start_p95_s'] for r in by],'o-',label=label)
    for ax,title in zip(axes,['Median completed tasks/s','Offered tasks completed (%)','Submission to start p95 (s)']):
        ax.set(xscale='log',xticks=count,xticklabels=count,xlabel='Worker processes',ylabel=title)
        ax.grid(alpha=.2)
    axes[0].legend()
    fig.suptitle('Golem gRPC bursts · 8-second worker timer')
    fig.savefig(GOLEM/'burst-comparison.png',dpi=160)
    plt.close(fig)
    fig,axes=plt.subplots(1,2,figsize=(10,4),layout='constrained')
    for workers in (4,16):
        by=[r for r in steady if r['workers']==workers]
        xs=[r['execution_ms'] for r in by]
        axes[0].plot(xs,[r['median_completed_per_window_second'] for r in by],'o-',label=f'{workers} workers')
        axes[1].plot(xs,[r['completion_p95_s'] for r in by],'o-',label=f'{workers} workers')
    for ax,title in zip(axes,['Median completed tasks/s','Submission to completion p95 (s)']):
        ax.set(xscale='log',xticks=xs,xticklabels=xs,xlabel='Worker timer (ms)',ylabel=title)
        ax.grid(alpha=.2)
    axes[0].legend()
    fig.suptitle('Golem sustained arrivals')
    fig.savefig(GOLEM/'sustained.png',dpi=160)
    plt.close(fig)

if __name__=='__main__':
    golem()
