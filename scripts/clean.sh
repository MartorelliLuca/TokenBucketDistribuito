#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."

echo "Scegli cosa vuoi pulire:"
echo "1) Container e rete"
echo "2) Container, rete e volumi del progetto"
echo "3) Container, rete, volumi e immagini del progetto"
echo "\n"
echo "----------------------------------------------------------------"
echo "----------------------------------------------------------------"
echo "\n"
echo "Attenzione: eliminando i volumi perdiamo le cache delle dipendenze e della compilazione."

#Attenzione: eliminando i volumi perdo le cache delle dipendenze e della compilazione.

read -r -p "Scelta [1-3]: " choice

case "$choice" in
    1)
        docker compose down
        ;;
    2)
        read -r -p "Confermi la cancellazione dei volumi? [y/N]: " confirm
        if [[ "$confirm" == "y" || "$confirm" == "Y" ]]; then
            docker compose down -v
        else
            echo "Operazione annullata."
        fi
        ;;
    3)
        read -r -p "Confermi la cancellazione di volumi e immagini? [y/N]: " confirm
        if [[ "$confirm" == "y" || "$confirm" == "Y" ]]; then
            docker compose down -v --rmi local
        else
            echo "Operazione annullata."
        fi
        ;;
    *)
        echo "Scelta non valida."
        exit 1
        ;;
esac
