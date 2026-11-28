ENV_FILE=".production.env"

# bun tailwindcss -i ./input.css -o ./static/css/style.css
# templ generate

rsync -uvrP --exclude ".git/" --delete --delete-excluded ./ pictureframe@pictureframe-new://home/pictureframe/pictureframe
ssh pictureframe@pictureframe-new "cd /home/pictureframe/pictureframe && sudo docker compose -f docker-compose-prod.yaml down && sudo docker compose -f docker-compose-prod.yaml up --build -d && sudo docker image prune -f"
./copy_static_folder.sh
