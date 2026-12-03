# Product Requirements Document

## Overview & Problem Statement

- What? a web application called petits-plats, that helps you plan your meal for the
week by suggesting seasonal dishes from various customisable criterias.
- Who? One household.
- Why? Finding the right balance between budget, healthiness and treating yourself when planning
meals are hard. 

## Application Goals

- Primary goal: Help user meet their budget and health monthly meal goals while offering dishes
variety and dietary flexibility during the week.
- Secondary goal: Create a customised dishes database from user inputs with various parameters
- Third goal: Visualise dishes consumption history 

## User Stories & Functional Requirements

| Priority | User Story | Acceptance Criteria |
| --- | --- | --- |
| P0 | The user wants to add a new dish so that it will be available as a dish suggestion | The dish should be added to the database with default values or values set by the user. |
| P0 | The user wants to plan future meals starting after the previous planned meal, based on dishes suggestions that have my overall goals taken into consideration | If there is no planned meal set, start from the current day. Planned meals should be saved in the database. The user should see the plan's scores the Healthiness, Budget, Time and number of Vegetarian dish before saving| 
| P1 | The user wants to modify an existing dish so that it will be available as a dish suggestion | The dish should be modified in the database with values set by the user. |
| P1 | The user wants to modify up to 2 weeks of existing planned meals | planned meals should be updatable in the database |
| P1 | The user wants to check the current scores | The average scores need to be calculated and displayed |
| P1 | The user wants to see specific favorite dishes more often than the rest in suggestion. | At least one favorite dish is suggest when generating a plan |
| P1 | The user wants to always see at least 2 recurrent dishes in suggestion |Suggestions should always contain at least 2 recurrent dishes but they can be discarded by the user | 
| P2 | The user wants to search for a specific dish based on name, time, price, healthiness, meal type and dish type | Dishes should be shown dynamically while typing in the search bar |


## User Experience & Design

### User Experience

Planning meals:
User sees the current calendar month and current date. 
User selects a number of days from the current date.
User clicks on generate a plan.
User sees dish suggestions and can select them for either Lunch or Dinner for the timeframe or
discard a dish, which will automatically be replaced by new and different suggestions.
User can see the overall plan before confirming/saving.

Adding a dish:
User sees all the current dishes.
User clicks on adding a dish.
User sees all the default values of the dish.
User clicks to modify values.
User clicks save.

### Design

The application logo should be 🥗.

Logos used in the User Interface:
- Time is ⏳
- Budget and Price is €
- Healthiness is 🥦

Scores should use emoji instead of numbers. For instance a dish with a score of 5 for Healthiness,
should show "🥦🥦🥦🥦🥦".

The application has three main screens:
- Planning
  - This is the main screen of the application. The user can start planning by selecting dates and
  dishes and see dishes suggestions
- Statistics
  - This is the screen where all goals are listed and can be modified
  - The use should be able to monitor all previous planned meals compare to goals
- Dishes Screen

## Parameters

### Dishes

| VariableName | Description | type | Notes | Optional (yes/no) |
| --- | --- | --- | --- | --- |
| dishName | Name of the dish | string | 80 characters max | no |
| dishDescription | Short description of the dish | string | 280 characters max | yes |
| dishOrigin | Is this home cooked ? Or mainly contains processed food? Or is it coming from a restaurant? | string | can only be either "homecooked", "processed" or "takeout" | no |
| dishTimeScore | Amount of time needed to make or get the dish | int | from "1 to 5", default is "3" | no |
| dishPriceScore | Overall price of the dish | int | from "1 to 5", default is "3" | no |
| dishHealthyScore | Overall healthiness of the dish | int | from "1 to 5", default is "3" | no |
| dishSeasonality | "all", "winter", "spring", "summer", "autumn" | string | can only be either "all", "winter", "spring", "summer" or "autumn". See #seasons | no |
| dishLeftovers | Will the dish have leftovers to be used in another meal? | boolean | "true" or "false", default is "false" | yes |
| dishVege | Is the dish vegetarian or not? | boolean | "true" or "false", default is "false" | no |
| dishStar | Is the dish an user favorite or not | boolean | "true" or "false", default is "false" | yes |
| dishAddedTime | Date of when a dish was added | date in format YYYY-MM-DD | | no |
| dishPlanHistory | All dates when the dish was planned | dates | | no |
| dishRecurrence | Should the dish be available as a recurrent meal (weekly, bi-weekly and monthly)? | string | can only be either "weekly", "bi-weekly" or "monthly". "weekly" = always shown in suggestions. "bi-weekly" = Only shown in suggestions 2 weeks after the time it was planned (Get the week number of the last entry of dishPlanHistory, add 2). "monthly" = Only shown in suggestion the next month after the last time it was planned (define the next month from getting the last month of the last entry of dishPlanHistory) | yes |
| dishWeekend | Should the dish be prepared during the week-end?   | boolean | "true" or "false", default is "false" | yes |

dishes.json defines some dishes that can be used out of the box.

### Seasons

seasons:
  - all: [January, February, March, April, May, June, July, August, September, October, November, December]
  - spring: [March, April, May]
  - summer: [June, July, August]
  - autumn: [September, October, November]
  - winter: [December, January, February] 

## Meal Goals

All dishes must have dish scores: a dishHealthyScore, a dishPriceScore and a dishTimeScore.
After meals are planned and saved, all dishes scores should be respectively added to global meals
scores: globalMealsHealthyScore, globalMealsPriceScore and globalMealsTimeScore.

Global meals goals: MealsHealthyScoreGoal, MealsPriceScoreGoal and MealsTimeScoreGoal should be initiated
and editable by the user and respectively represent the target of the 3 global meals scores. The
global meals goals should range from 1 to 5 and the default value should be 3.

## Dish Origin Goals

Dish Origin Goals represent the ideal distribution of dishes per origin. The default value for
homecooked is 60%, processed 25% and takeout 15%.

## Dishes suggestions

Dishes suggestions should help the user to meet the global score by showing dishes that will
influence the global meals scores toward the meals goals.
The number of dishes suggestions should be equal to the number of meals for the selected days + 33%. 
Always show at least 2 dishWeekend types of dish if week-end is selected. Show dishes based on 
Dish Origin Goals and Global Meals goals.
Always show recurrent dishes based on their reccurence.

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