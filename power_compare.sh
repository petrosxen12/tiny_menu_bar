#!/bin/bash

# usage: ./power_compare.sh [service-name]
SERVICE_NAME=${1:-system-monitor-toolbar.service}

# directory to store results
RESULTS_DIR=./power_runs
mkdir -p $RESULTS_DIR

# find PID of the service
PID=$(systemctl --user show -p MainPID --value $SERVICE_NAME)
if [[ -z $PID || $PID == 0 ]]; then # systemd reports 0 when not running
  echo "Service $SERVICE_NAME is not running or no PID found."
  exit 1
fi

echo "Monitoring PID=$PID of service $SERVICE_NAME"

# CPU time used so far by the service, in clock ticks (utime + stime)
cpu_ticks() {
  sed 's/^.*) //' "/proc/$PID/stat" | awk '{print $12 + $13}'
}
START_TICKS=$(cpu_ticks)
START_TIME=$(date +%s.%N)

# run powerstat and save output
RUN_TIMESTAMP=$(date +"%Y%m%d_%H%M%S")
OUTPUT_FILE="$RESULTS_DIR/powerstat_$RUN_TIMESTAMP.txt"

# Powerstat monitor with count 30 (2 sec interval for 1 min) as baseline
sudo powerstat -d 0 2 30 > $OUTPUT_FILE &

POWERSTAT_PID=$!

# also monitor powerjoular if installed
if command -v powerjoular &> /dev/null
then
  echo "Running powerjoular for PID $PID"
  powerjoular -p $PID -o "$RESULTS_DIR/powerjoular_$RUN_TIMESTAMP.csv" &
  POWERJOULAR_PID=$!
else
  echo "powerjoular not found, skipping"
fi

# wait until powerstat completes
wait $POWERSTAT_PID

# average CPU usage over the whole run, as a percentage of one core
CPU_USAGE=$(awk -v ticks=$(( $(cpu_ticks) - START_TICKS )) -v hz="$(getconf CLK_TCK)" \
  -v start="$START_TIME" -v end="$(date +%s.%N)" \
  'BEGIN {printf "%.3f", 100 * ticks / hz / (end - start)}')

# kill powerjoular if running
if [[ ! -z $POWERJOULAR_PID ]]; then
  kill $POWERJOULAR_PID
fi

# aggregate CPU profile using pprof (if the Go http/pprof endpoint is exposed on localhost:6060)
if curl -s http://localhost:6060/debug/pprof/profile > /dev/null 2>&1
then
  echo "Collecting pprof CPU profile for 30 seconds"
  go tool pprof -seconds=30 http://localhost:6060/debug/pprof/profile > "$RESULTS_DIR/pprof_$RUN_TIMESTAMP.txt"
else
  echo "pprof endpoint not available, skipping CPU profile"
fi

# powerstat reports e.g. "System:   7.12 Watts on average with standard deviation 0.50"
# ("CPU:" instead of "System:" when it reads RAPL)
MEAN_POWER=$(awk '/Watts on average/ {print $2; exit}' "$OUTPUT_FILE")

# write summary
SUMMARY_FILE="$RESULTS_DIR/summary.csv"
if ! test -f $SUMMARY_FILE; then
  echo "run_timestamp,mean_power_w,CPU_percent" > $SUMMARY_FILE
fi

echo "$RUN_TIMESTAMP,$MEAN_POWER,$CPU_USAGE" >> $SUMMARY_FILE

echo "Run $RUN_TIMESTAMP summary:"
echo "Mean power (W): $MEAN_POWER"
echo "CPU usage %: $CPU_USAGE"

echo "Data saved in $OUTPUT_FILE and summary in $SUMMARY_FILE"
