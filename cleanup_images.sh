cd static/images/random;
echo "Cleaning up images. 🧹"

files=*.jpg
minimumWidth=1920
minimumHeight=1080

for f in $files
do
    imageWidth=$(identify -format "%w" "$f")
    imageHeight=$(identify -format "%h" "$f")

    if [ "$imageWidth" -gt "$minimumWidth" ] || [ "$imageHeight" -gt "$minimumHeight" ]; then
        echo "resizing image"
        mogrify -resize ''"$minimumWidth"x"$minimumHeight"'' $f
    fi
done
echo "Images resized. 👍"
