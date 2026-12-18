# Product Requirements Document

## Overview

- What? a web application called petits-plats, that helps you plan your meal for the week by
suggesting seasonal dishes from various customisable criterias.
- Who? One household.
- Why? Finding the right balance between budget, healthiness and treating yourself when planning
meals is hard. 

## Application Goals

- Primary goal: Help user meet their budget and health monthly meal goals while offering dishes
variety and dietary flexibility during the week.
- Secondary goal: Create a customised dishes database from user inputs with various parameters
- Third goal: Visualise dishes consumption history 

## Definition of Data

### Dish

Here is the definition of a Dish in the database:

| VariableName | Description | type | Notes | Optional (yes/no) |
| --- | --- | --- | --- | --- |
| dishName | Name of the dish | string | 80 characters max | no |
| dishDescription | Short description of the dish | string | 280 characters max | yes |
| dishOrigin | Is this home cooked ? Or mainly contains processed food? Or is it coming from a restaurant? | string | can only be either "Homecooked", "Processed" or "Takeout" | no |
| dishHealthyScore | Overall healthiness of the dish | int | from "1 to 10", default is "5" | no |
| dishPriceScore | Overall price of the dish, 1 per 5euro | int | from "1 to 10", default is "5" | no |
| dishSeasonality | "all", "winter", "spring", "summer", "autumn" | string | can only be either "all", "winter", "spring", "summer" or "autumn". See #seasons | no |
| dishLeftovers | Will the dish have leftovers to be used in another meal? | boolean | "true" or "false", default is "false" | yes |
| dishVege | Is the dish vegetarian or not? | boolean | "true" or "false", default is "false" | no |
| dishFavorite | Is the dish an user favorite or not | boolean | "true" or "false", default is "false" | yes |
| dishAddedTime | Date of when a dish was added | date in format YYYY-MM-DD | | no |
| dishPlanHistory | All dates when the dish was planned plus if it was for a Lunch or a Dinner| dates + Lunch or Dinner | | no |
| dishRecurrence | Should the dish be available as a recurrent meal (weekly, bi-weekly and monthly)? | string | can only be either "weekly", "bi-weekly" or "monthly". "weekly" = always shown in suggestions. "bi-weekly" = Only shown in suggestions 2 weeks after the time it was planned (Get the week number of the last entry of dishPlanHistory, add 2). "monthly" = Only shown in suggestion the next month after the last time it was planned (define the next month from getting the last month of the last entry of dishPlanHistory) | yes |
| dishWeekend | Should the dish be prepared during the week-end?   | boolean | "true" or "false", default is "false" | yes |

dishesHomecooked.json, dishesProcessed.json and dishesTakeout.json defines some dishes that must be
used out of the box.

#### Leftovers

When a Dish has "dishLeftovers = True", it means that when it's suggested and planned, the dish can
be splitted in half (Main and Remains) thus can be planned twice. The Main Dish and the Remains Dish
have the same Healthy Score but the Price Score will be splitted equally between the Main Dish and
the Remains Dish.

#### Seasons

"Seasons" are groups of months. They should be defined as follows:

  - all: [January, February, March, April, May, June, July, August, September, October, November, December]
  - spring: [March, April, May]
  - summer: [June, July, August]
  - autumn: [September, October, November]
  - winter: [December, January, February] 

### Meals

"Meals" refers to all "Dish" that was planned and save for each day.

#### Meals Scores

The application should keep track of "Meals Scores" for each "Meals" in the database.

- MealsHealthyScore = average dishHealthyScore of the meals planned for a day; the displayed score
is the average across planned days
- MealsPriceScore = average dishPriceScore of the meals planned for a day; the displayed score is
the average across planned days

## Suggested Dish

A "Suggested Dish" is a "Dish" shown to the user during the planning phase in the planning screen.

The number of "Suggested Dish" should be equal to two times the number of days selected by the user
+ an addition 33%: 

- numberOfMeals = numberOfSelectedDays * 2
- numberofSuggestedDish = numberOfMeals + integer(numberOfMeals * 0.33)

An algorithm, called "algoDishSuggestions" will be used to select multiple "Suggested Dish" and
can be described as follows:

- Add all "Dish" with "dishSeasonality = all" + all "Dish" with "dishSeasonality = current season"
in "tempListDishes",
- Remove all "Dish" with "dishRecurrence = weekly" from "tempListDishes"
- For "Dish" in "tempListDishes" with "dishRecurrence = bi-weekly", if "dishPlanHistory" contains
the week before the current week, remove them from "tempListDishes",
- For Dish in "tempListDishes" with "dishRecurrence = monthly", if "dishPlanHistory" contains
the month before the current month, remove them from "tempListDishes",
- Sort "tempListDishes" by "Dish" by less entries in "dishPlanHistory",
- From the top of "tempListDishes" add the first "integer(numberOfMeals * 0.6)" "Homecooked" "Dish"
with a ""dishHealthyScore" >= "3"" save it in "suggestedDishList" then remove it from
"tempListDishes". 
- From the top of "tempListDishes" add the first "integer(numberOfMeals * 0.25)" "Processed" Dish
with a ""dishHealthyScore" >= "3"" save it in "suggestedDishList" then remove it from
"tempListDishes". 
- From the top of "tempListDishes" add the first "integer(numberOfMeals * 0.15)" "Takeout" Dish in
"suggestedDishList" then remove it from "tempListDishes". 
- Add "numberOfMeals * 0.33" randoms "Dish" from "tempListDishes" to "suggestedDishList" and remove
them from "tempListDishes". 
- Add the first "Dish" with "dishWeekend = True" from "tempListDishes" to "suggestedDishList" and
remove it from "tempListDishes".
- If there is no "Homecooked" "Dish" with a healthy score less than "3" in "suggestedDishList", add
the first "Homecooked" "Dish" with a healthy score less than "3" to "suggestedDishList", do nothing
if there is none.
- If there is no "Proceessed" "Dish" with a healthy score less than "3" in "suggestedDishList", add
the first "Homecooked" "Dish" with a healthy score less than "3" to "suggestedDishList", do nothing
if there is none.
- If there is no "Takeout" "Dish" with a healthy score less than "3" in "suggestedDishList", add
the first "Homecooked" "Dish" with a healthy score less than "3" to "suggestedDishList", do nothing
if there is none.
- For any "Dish" with "dishLeftovers = True", add the same "Dish" again in "suggestedDishList".
- From all Dish with "dishFavorite = True" pick 2 with the least "dishPlanHistory" entries and 
matching the current season to "suggestedDishList".


## Design & User Experience

### Design

The application logo should be 🥗.

Prefer logo instead of name in the User Interface.

Logos used in the User Interface:

- Budget and Price: €
- Healthiness: 🥦
- Configuration: ⚙️
- Statistics: 📊
- Library: 📚
- Planning: 🗓️
- Leftovers: ♻️
- weekly: ⏰ W
- bi-weekly: ⏰ 2W
- monthly: ⏰ M

Dishes logos:

- Homecooked: 🥘
- Processed: 🥫
- Takeout: 🍕

Seasons:

- all: 🌲
- winter: ❄️
- spring: 🌸
- summer: ☀️
- autumn: 🍁

Vegetarian: 🥬

### User Experience

The application has four main screens:

- **Planning**: Main screen of the application. 
  - The main section is a calendar and should be at the forefront showing the current month. Past
    "Planned Meals" should always be visible without taking too much space. The user should be able
    to browse past and future month and automatically go back to the current month via a "today"
    button. The user can select the next non "Planned Date" up to two weeks in advance. After
    selecting at least one day, a new button shows up "Generate Plan".
      - Clicking the "Generate Plan" will show two new sections
        - Suggested: All "Suggested Dish" from "suggestedDishList" based on the
        "algoDishSuggestions",
        - Recurrent: All "Dish" with "dishRecurrence = weekly",
        - Custom: A search bar which will allow to add any "Dish" to be added to the Plan.        
      The user should now drag and drop "Dish" from the Suggested or Recurrent section into one
      of the Lunch or Dinner bucket for a selected day.
      When all buckets for the selected days are filled, show a "Save Plan" button that will update
      the calendar and the "dishPlanHistory" of all "Planned Dish" accordingly.
  - The top right section side shows "MealsHealthyScore", "MealsPriceScore".  
- **Dishes Library**: Where all dishes are listed and can be modified.
  - The main focus should be on a "Search bar". 
    - Typing in the "Search bar" should automatically update the list of dishes.
  - On top the "Search bar", there should be buttons to filter the list of dishes
    - "Homecooked", "Processed", "Takeout", "Favorite", "Winter", "Spring", "Summer", "Autumn",
    "Vegetarian", "weekly", "bi-weekly", "monthly" and "Leftovers".
  - The rest of the page should be the list of dishes sorted by the most recent addition. The
  maximun of dishes shown per "page" is 20.
    - The list should be sortable by "dishHealthyScore", "dishPriceScore" and number of entries in
    "dishPlanHistory".
- **Statistics**: Monitor previous "Planned Meals".
  - Show "MealsHealthyScore" and "MealsPriceScore" for
    - Last week
    - Last month
    - Last 6 months
    - Last year
- **Configuration**: Configure the application and various score
  - "MealsHealthyScore" and "MealsPriceScore" should be editable
  - The percentage of "Homecooked", "Processed" and "Takeout" dishes used in "algoDishSuggestions" =
  should be editable
  - The last twenty lines of logs should be shown at the bottom of the screen.

## Logs

The application and the database should keep their logs in a dedicated folder called "logs".
Only WARN, ERROR and Critical should be saved.

## Out of Scope

- Calculating the different dishes scores for the user.

## Dependencies & Risks

- Technical Dependencies: 
    - The application should be written in GO, 
    - The database should be SQLite.
    - The implementation and code should be as simple as possible.
    - The web application should support the latest versions of Safari and Firefox.
    - The web application should be responsive.
    - The web application User Interface should be designed for iPadOS and follow Apple's Guidelines.
    - No network communication is required (i.e localhost only).
- Risks: 
    - Application not handling errors correctly. 
    - The database becomes too large.